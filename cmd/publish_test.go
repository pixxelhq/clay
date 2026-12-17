package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pixxelhq/clay/pkg/docker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRegistry records the requests it receives and answers version lookups
// with versionStatus.
type fakeRegistry struct {
	mu       sync.Mutex
	requests []string
}

func newFakeRegistry(t *testing.T, versionStatus int) (*fakeRegistry, *httptest.Server) {
	t.Helper()
	fr := &fakeRegistry{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fr.mu.Lock()
		fr.requests = append(fr.requests, r.Method+" "+r.URL.Path)
		fr.mu.Unlock()

		if r.Method == http.MethodGet {
			w.WriteHeader(versionStatus)
			body := `{"data":{}}`
			if versionStatus == http.StatusNotFound {
				body = `{"error":"block with the given name and version does not exists"}`
			}
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(server.Close)
	return fr, server
}

// setupPublishDir creates a block project with a clay.yaml in a temp dir and
// makes it the working directory with an empty PATH so no docker command runs.
func setupPublishDir(t *testing.T) string {
	t.Helper()
	projectDir := t.TempDir()
	clayYAML := "name: myblock\nversion: 0.0.1\nbuild:\n  python_version: \"3.10\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "clay.yaml"), []byte(clayYAML), 0644))

	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(projectDir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	t.Setenv("PATH", t.TempDir())
	return projectDir
}

// setupPublishProject creates a publish test dir and points package-level flags at registryURL.
func setupPublishProject(t *testing.T, registryURL string) string {
	t.Helper()
	projectDir := setupPublishDir(t)

	oldClay, oldDocker, oldDockerfile := clayRegistry, dockerRegistry, dockerfilePath
	clayRegistry, dockerRegistry, dockerfilePath = registryURL, "registry.example.com", ""
	t.Cleanup(func() { clayRegistry, dockerRegistry, dockerfilePath = oldClay, oldDocker, oldDockerfile })

	return projectDir
}

func TestPublish_ExistingVersionStopsBeforeBuild(t *testing.T) {
	fr, server := newFakeRegistry(t, http.StatusOK)
	setupPublishProject(t, server.URL)

	err := publishBlockCmd(nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
	assert.Contains(t, err.Error(), "hint: bump `version` in clay.yaml")
	assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests, "only the version lookup should reach the registry")
	assert.NotErrorIs(t, err, docker.ErrDaemonUnavailable, "build should not start")
}

func TestPublish_ExistingVersionWithLeadingVStopsBeforeBuild(t *testing.T) {
	fr, server := newFakeRegistry(t, http.StatusOK)
	projectDir := setupPublishProject(t, server.URL)
	clayYAML := "name: myblock\nversion: v0.0.1\nbuild:\n  python_version: \"3.10\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "clay.yaml"), []byte(clayYAML), 0644))

	err := publishBlockCmd(nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "myblock v0.0.1 is already published")
	assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
	assert.NotErrorIs(t, err, docker.ErrDaemonUnavailable, "build should not start")
}

func TestPublish_NonSemanticVersionStopsBeforeBuild(t *testing.T) {
	fr, server := newFakeRegistry(t, http.StatusNotFound)
	projectDir := setupPublishProject(t, server.URL)
	clayYAML := "name: myblock\nversion: latest\nbuild:\n  python_version: \"3.10\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "clay.yaml"), []byte(clayYAML), 0644))

	err := publishBlockCmd(nil, nil)

	require.Error(t, err)
	assert.Equal(t, "version \"latest\" is not a semantic version\nhint: use a version such as 0.0.1", err.Error())
	assert.Empty(t, fr.requests)
}

func TestPublish_NewVersionGoesOnToBuild(t *testing.T) {
	fr, server := newFakeRegistry(t, http.StatusNotFound)
	setupPublishProject(t, server.URL)

	err := publishBlockCmd(nil, nil)

	// The build itself fails at the Docker daemon check because PATH is
	// empty; what matters is that publish got past the registry check and
	// started the build.
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "already published")
	assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
	assert.ErrorIs(t, err, docker.ErrDaemonUnavailable, "build should have started")
}

func TestPublish_RegistryErrorStopsBeforeBuild(t *testing.T) {
	_, server := newFakeRegistry(t, http.StatusInternalServerError)
	setupPublishProject(t, server.URL)

	err := publishBlockCmd(nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "httpStatusCode: 500")
	assert.NotErrorIs(t, err, docker.ErrDaemonUnavailable, "build should not start when the registry check fails")
}

func savePublishFlags(t *testing.T) {
	t.Helper()
	origClay, origDocker, origDockerfile, origCatalog := clayRegistry, dockerRegistry, dockerfilePath, catalogURL
	t.Cleanup(func() {
		resetNamedFlags(t, []string{"publish"}, "docker-registry", "clay-registry", "file", "catalog-url")
		RootCmd.SetArgs(nil)
		clayRegistry = origClay
		dockerRegistry = origDocker
		dockerfilePath = origDockerfile
		catalogURL = origCatalog
	})
}

func runPublishViaRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	savePublishFlags(t)
	clayRegistry, dockerRegistry, dockerfilePath, catalogURL = "", "", "", ""
	RootCmd.SetArgs(args)

	var err error
	out := captureStdout(t, func() {
		err = RootCmd.Execute()
	})
	return out, err
}

func TestPublish_RegistryHostResolution(t *testing.T) {
	t.Setenv("CLAY_REGISTRY_HOST", "")

	t.Run("uses CLAY_REGISTRY_HOST when --clay-registry is omitted", func(t *testing.T) {
		fr, server := newFakeRegistry(t, http.StatusOK)
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", server.URL)

		out, err := runPublishViaRoot(t, "publish")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
		assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
		assert.Empty(t, out)
	})

	t.Run("trims trailing slash from CLAY_REGISTRY_HOST", func(t *testing.T) {
		fr, server := newFakeRegistry(t, http.StatusOK)
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", server.URL+"/")

		out, err := runPublishViaRoot(t, "publish")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
		assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
		assert.Empty(t, out)
	})

	t.Run("--clay-registry flag overrides CLAY_REGISTRY_HOST and trims trailing slash", func(t *testing.T) {
		fr, server := newFakeRegistry(t, http.StatusOK)
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", "http://127.0.0.1:1")

		out, err := runPublishViaRoot(t, "publish", "--clay-registry", server.URL+"/")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
		assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
		assert.Empty(t, out)
	})

	t.Run("explicit empty --clay-registry falls back to CLAY_REGISTRY_HOST", func(t *testing.T) {
		fr, server := newFakeRegistry(t, http.StatusOK)
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", server.URL)

		out, err := runPublishViaRoot(t, "publish", "--clay-registry", "")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
		assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
		assert.Empty(t, out)
	})

	t.Run("errors with shared hint when neither --clay-registry nor CLAY_REGISTRY_HOST is set", func(t *testing.T) {
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", "")

		out, err := runPublishViaRoot(t, "publish")

		require.Error(t, err)
		assert.Equal(t, "no Clay registry URL given\nhint: pass --clay-registry <url> or set CLAY_REGISTRY_HOST", err.Error())
		assert.Empty(t, out)
	})

	t.Run("whitespace-only CLAY_REGISTRY_HOST counts as unset", func(t *testing.T) {
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", "   ")

		out, err := runPublishViaRoot(t, "publish")

		require.Error(t, err)
		assert.Equal(t, "no Clay registry URL given\nhint: pass --clay-registry <url> or set CLAY_REGISTRY_HOST", err.Error())
		assert.Empty(t, out)
	})

	t.Run("adds http:// to a URL without a scheme", func(t *testing.T) {
		fr, server := newFakeRegistry(t, http.StatusOK)
		setupPublishDir(t)
		t.Setenv("CLAY_DOCKER_REGISTRY", "registry.example.com")
		t.Setenv("CLAY_REGISTRY_HOST", strings.TrimPrefix(server.URL, "http://"))

		out, err := runPublishViaRoot(t, "publish")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "myblock 0.0.1 is already published")
		assert.Equal(t, []string{"GET /v1/blocks/myblock/versions/0.0.1"}, fr.requests)
		assert.Empty(t, out)
	})
}
