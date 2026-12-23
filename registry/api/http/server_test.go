package http

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/pixxelhq/clay/registry/config"

	"github.com/gin-gonic/gin"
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

func TestConfigureStoreConnectionErrorHasNoCredentials(t *testing.T) {
	err := newUnreachableDBServer(t).ConfigureStore()
	assertNoCredentials(t, err)
	assert.EqualError(t, err, wantConnErr)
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

func TestPingDoesNotNeedTheDatabase(t *testing.T) {
	svr := NewServer()
	require.NoError(t, svr.MapHealthRoutes())

	recorder := httptest.NewRecorder()
	svr.Router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"status":"ok"}`, recorder.Body.String())
}

func TestConfigureStoreStopsWhenTheDatabaseDoesNotAnswer(t *testing.T) {
	silentDB, err := net.Listen("tcp", testDBHost+":0")
	require.NoError(t, err)
	t.Cleanup(func() { silentDB.Close() })

	svr := newUnreachableDBServer(t)
	svr.Cfg.DBPort = silentDB.Addr().(*net.TCPAddr).Port

	result := make(chan error, 1)
	go func() { result <- svr.ConfigureStore() }()

	select {
	case err := <-result:
		assertNoCredentials(t, err)
		assert.Contains(t, err.Error(), "i/o timeout")
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for a database that does not answer")
	}
}

func TestServerRunsInReleaseModeByDefault(t *testing.T) {
	t.Setenv(gin.EnvGinMode, "")
	prev := gin.Mode()
	t.Cleanup(func() { gin.SetMode(prev) })
	NewServer()
	assert.Equal(t, gin.ReleaseMode, gin.Mode())
}
