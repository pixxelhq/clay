package http

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	llog "log"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/pixxelhq/clay/registry/config"
	store "github.com/pixxelhq/clay/registry/internal/store/sqlc"
	"github.com/pixxelhq/clay/registry/pkg/block"
	"github.com/pixxelhq/clay/registry/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/lib/pq"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

const (
	databaseStartupTimeout = 60 * time.Second
	healthCheckTimeout     = 2 * time.Second
)

type Server struct {
	Router *gin.Engine
	Cfg    *config.Config
	Store  store.Store

	Block block.Service

	db            *sql.DB
	databaseReady atomic.Bool
}

func NewServer() *Server {
	if os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	return &Server{
		Router: gin.Default(),
	}
}

func (svr *Server) Init() {
	// don't change the order of the functions
	requireFn(
		svr.LoadConfig,
		svr.InitLogger,
		svr.ConfigureStore,
		svr.ConfigureService,
		svr.MapHealthRoutes,
		svr.MapRoutes,
		svr.ConfigureSwagger,
		svr.ConfigureMetric,
	)
}

func (svr *Server) PrepareDatabase() error {
	if err := svr.waitForDatabase(svr.db.PingContext, databaseStartupTimeout); err != nil {
		return err
	}
	if err := svr.RunMigration(); err != nil {
		return err
	}
	svr.databaseReady.Store(true)
	log.Info("database is ready")
	return nil
}

func (svr *Server) LoadConfig() error {
	err := config.Load()
	if err != nil {
		return err
	}

	svr.Cfg = &config.App
	return nil
}

func (svr *Server) InitLogger() error {
	return log.InitLogger(svr.Cfg.LogLevel)
}

func (svr *Server) dsn() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", svr.Cfg.DBUserName, svr.Cfg.DBPassword, svr.Cfg.DBHost, svr.Cfg.DBPort, svr.Cfg.DBName)
}

func (svr *Server) dbConnError(err error) error {
	var (
		opErr *net.OpError
		pqErr *pq.Error
	)
	reason := "unknown error"
	switch {
	case errors.As(err, &pqErr):
		reason = pqErr.Code.Name()
	case errors.As(err, &opErr):
		reason = opErr.Err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timed out"
	}
	return fmt.Errorf("cannot connect to database %q on host %q: %s", svr.Cfg.DBName, svr.Cfg.DBHost, reason)
}

// A pq.Connector does not connect yet, so this works before the database is
// up, and unlike sql.Open it lets a ping's context cut off a dial that hangs.
func (svr *Server) ConfigureStore() error {
	connector, err := pq.NewConnector(svr.dsn())
	if err != nil {
		return svr.dbConnError(err)
	}
	conn := sql.OpenDB(connector)

	svr.db = conn
	svr.Store = store.NewStore(conn)
	return nil
}

func (svr *Server) waitForDatabase(ping func(context.Context) error, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	delay := 500 * time.Millisecond
	for attempt := 1; ; attempt++ {
		attemptCtx, cancelAttempt := context.WithTimeout(ctx, healthCheckTimeout)
		err := pingWithin(attemptCtx, ping)
		cancelAttempt()
		if err == nil {
			return nil
		}
		connErr := svr.dbConnError(err)
		if time.Now().Add(delay).After(deadline) {
			return fmt.Errorf("%w (gave up after %s)", connErr, timeout)
		}
		log.Errorf("%v; retry %d in %s", connErr, attempt, delay)
		time.Sleep(delay)
		delay = min(delay*2, 5*time.Second)
	}
}

// lib/pq answers a context that ends by asking the server to cancel, so a
// ping to a database that does not answer would block past the deadline.
func pingWithin(ctx context.Context, ping func(context.Context) error) error {
	result := make(chan error, 1)
	go func() { result <- ping(ctx) }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (svr *Server) RunMigration() error {
	src, err := source.Open(svr.Cfg.DBMigrationPath)
	if err != nil {
		return fmt.Errorf("failed to load migrations from %s: %w", svr.Cfg.DBMigrationPath, err)
	}

	m, err := migrate.NewWithSourceInstance("file", src, svr.dsn())
	if err != nil {
		return svr.dbConnError(err)
	}

	defer m.Close()

	return applyMigrations(m.Up)
}

// A failed migration stops the server and is never rolled back: a rollback
// would run the down migration of the last migration that worked.
func applyMigrations(up func() error) error {
	if err := up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}

func (svr *Server) ConfigureService() error {
	if svr.Store == nil {
		return fmt.Errorf("store must be configured before the services")
	}

	blockService := block.New(svr.Store)
	svr.Block = blockService

	return nil
}

func (svr *Server) ConfigureSwagger() error {
	svr.Router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))
	return nil
}

func (svr *Server) ConfigureMetric() error {
	svr.Router.GET("/metrics", func(ctx *gin.Context) {
		h := promhttp.Handler()
		h.ServeHTTP(ctx.Writer, ctx.Request)
	})
	return nil
}

func requireFn(fns ...func() error) {
	for _, fn := range fns {
		if err := fn(); err != nil {
			llog.Fatalf("error: %v\n", err)
		}
	}
}

func (svr *Server) MapHealthRoutes() error {
	svr.Router.GET("/ping", func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	svr.Router.GET("/healthz", func(ctx *gin.Context) {
		if !svr.databaseAvailable(ctx) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return nil
}

func (svr *Server) databaseAvailable(ctx context.Context) bool {
	if !svr.databaseReady.Load() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()
	return pingWithin(ctx, svr.db.PingContext) == nil
}

func (svr *Server) requireDatabaseReady(ctx *gin.Context) {
	if !svr.databaseReady.Load() {
		ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, &RegistryResponse[any]{
			Error: "the registry is waiting for its database",
		})
		return
	}
	ctx.Next()
}

func (svr *Server) Listen() (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf(":%d", svr.Cfg.HTTPPort))
}

func (svr *Server) Serve(listener net.Listener) error {
	return svr.Router.RunListener(listener)
}
