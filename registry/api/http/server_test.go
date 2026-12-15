package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pixxelhq/clay/registry/config"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDBUser     = "clayuser"
	testDBPassword = "s3cr3t-pw"
	testDBHost     = "127.0.0.1"
	testDBName     = "clay_test_db"
)

func newUnreachableDBServer(t *testing.T) *Server {
	t.Helper()
	migrationPath, err := filepath.Abs("../../internal/store/migrations")
	require.NoError(t, err)
	return &Server{
		Cfg: &config.Config{
			DBUserName:      testDBUser,
			DBPassword:      testDBPassword,
			DBHost:          testDBHost,
			DBPort:          1, // nothing listens here, so connecting fails fast
			DBName:          testDBName,
			DBMigrationPath: "file://" + migrationPath,
		},
	}
}

const wantConnErr = `cannot connect to database "clay_test_db" on host "127.0.0.1": connect: connection refused`

func assertNoCredentials(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	msg := err.Error()
	assert.NotContains(t, msg, testDBPassword)
	assert.NotContains(t, msg, testDBUser)
	assert.NotContains(t, msg, "postgres://")
}

func TestRunMigrationConnectionErrorHasNoCredentials(t *testing.T) {
	err := newUnreachableDBServer(t).RunMigration()
	assertNoCredentials(t, err)
	assert.EqualError(t, err, wantConnErr)
}

func TestWaitForDatabaseConnectionErrorHasNoCredentials(t *testing.T) {
	svr := newUnreachableDBServer(t)
	require.NoError(t, svr.ConfigureStore())

	err := svr.waitForDatabase(svr.db.PingContext, time.Second)
	assertNoCredentials(t, err)
	assert.EqualError(t, err, wantConnErr+" (gave up after 1s)")
}

func TestWaitForDatabaseRetriesUntilTheDatabaseIsUp(t *testing.T) {
	svr := newUnreachableDBServer(t)
	attempts := 0
	ping := func(context.Context) error {
		attempts++
		if attempts < 3 {
			return errors.New("connection refused")
		}
		return nil
	}

	require.NoError(t, svr.waitForDatabase(ping, 10*time.Second))
	assert.Equal(t, 3, attempts)
}

func TestWaitForDatabaseStopsAHangingPingAtTheTimeout(t *testing.T) {
	svr := newUnreachableDBServer(t)
	hangingPing := func(context.Context) error {
		select {}
	}

	start := time.Now()
	err := svr.waitForDatabase(hangingPing, 200*time.Millisecond)
	assert.Less(t, time.Since(start), 2*time.Second)
	assert.EqualError(t, err, `cannot connect to database "clay_test_db" on host "127.0.0.1": timed out (gave up after 200ms)`)
}

func TestWaitForDatabaseRetriesAfterAHangingPing(t *testing.T) {
	svr := newUnreachableDBServer(t)
	var pings atomic.Int32
	hangThenAnswer := func(ctx context.Context) error {
		if pings.Add(1) == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}

	err := svr.waitForDatabase(hangThenAnswer, 2*healthCheckTimeout)

	require.NoError(t, err)
	assert.Equal(t, int32(2), pings.Load())
}

func newWaitingServer(t *testing.T) *Server {
	t.Helper()
	svr := NewServer()
	svr.Cfg = newUnreachableDBServer(t).Cfg
	require.NoError(t, svr.ConfigureStore())
	require.NoError(t, svr.MapHealthRoutes())
	require.NoError(t, svr.MapRoutes())
	return svr
}

func get(svr *Server, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	svr.Router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestPingAnswersWhileWaitingForTheDatabase(t *testing.T) {
	recorder := get(newWaitingServer(t), "/ping")
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"status":"ok"}`, recorder.Body.String())
}

func TestHealthzIsUnavailableWhileWaitingForTheDatabase(t *testing.T) {
	recorder := get(newWaitingServer(t), "/healthz")
	assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	assert.JSONEq(t, `{"status":"unavailable"}`, recorder.Body.String())
}

func TestHealthzIsUnavailableWhenTheDatabaseGoesAway(t *testing.T) {
	svr := newWaitingServer(t)
	svr.databaseReady.Store(true)

	recorder := get(svr, "/healthz")
	assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
}

func TestBlockEndpointsAreUnavailableWhileWaitingForTheDatabase(t *testing.T) {
	recorder := get(newWaitingServer(t), "/v1/blocks")
	assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	assert.JSONEq(t, `{"data":null,"error":"the registry is waiting for its database"}`, recorder.Body.String())
}

func TestServerRunsInReleaseModeByDefault(t *testing.T) {
	t.Setenv(gin.EnvGinMode, "")
	prev := gin.Mode()
	t.Cleanup(func() { gin.SetMode(prev) })
	NewServer()
	assert.Equal(t, gin.ReleaseMode, gin.Mode())
}

func TestRunMigrationBadMigrationPathIsNotAConnectionError(t *testing.T) {
	svr := newUnreachableDBServer(t)
	svr.Cfg.DBMigrationPath = "file://" + filepath.Join(t.TempDir(), "missing")

	err := svr.RunMigration()
	assertNoCredentials(t, err)
	assert.Contains(t, err.Error(), "failed to load migrations from "+svr.Cfg.DBMigrationPath)
	assert.NotContains(t, err.Error(), "cannot connect to database")
}

func TestDBConnErrorDropsUnknownErrors(t *testing.T) {
	svr := newUnreachableDBServer(t)
	_, parseErr := url.Parse("postgres://" + testDBUser + ":" + testDBPassword + "@" + testDBHost + ":bad/" + testDBName)
	require.Error(t, parseErr)

	err := svr.dbConnError(parseErr)
	assertNoCredentials(t, err)
	assert.EqualError(t, err, `cannot connect to database "clay_test_db" on host "127.0.0.1": unknown error`)
}

func TestApplyMigrationsReturnsTheError(t *testing.T) {
	migrationErr := errors.New("migration failed: syntax error")

	err := applyMigrations(func() error { return migrationErr })
	assert.ErrorIs(t, err, migrationErr)
	assert.EqualError(t, err, "running migrations: migration failed: syntax error")
}

func TestApplyMigrationsAcceptsNoChange(t *testing.T) {
	assert.NoError(t, applyMigrations(func() error { return migrate.ErrNoChange }))
	assert.NoError(t, applyMigrations(func() error { return nil }))
}
