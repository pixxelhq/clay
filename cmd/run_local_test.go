package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pixxelhq/clay/pkg/config"
	"github.com/pixxelhq/clay/pkg/docker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLocalRunInputs_GivesAbsolutePathsAndNoMounts(t *testing.T) {
	dir := inTempDir(t, "scene.tif", "image.json", "in.json")

	r, err := newLocalRunInputs([]string{"image=./scene.tif", "meta=@image.json", "text=hi"}, "in.json", "")

	require.NoError(t, err)
	assert.Equal(t, []string{
		"--input", "image=" + filepath.Join(dir, "scene.tif"),
		"--input", "meta=@" + filepath.Join(dir, "image.json"),
		"--input", "text=hi",
		"--input-file", filepath.Join(dir, "in.json"),
	}, r.args)
	assert.Empty(t, r.mounts)
}

func TestRunLocal_RejectsAnImage(t *testing.T) {
	err := runLocal(t.TempDir(), &config.Config{}, []string{"my-block:0.1.0"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `--local runs the code in this project, so it takes no image, got "my-block:0.1.0"`)
}

func TestMissingModuleHint(t *testing.T) {
	pip := &config.Config{Bulid: &config.Build{DependencyFile: "requirements.txt"}}
	conda := &config.Config{Bulid: &config.Build{Conda: true, DependencyFile: "conda.yaml"}}

	cases := []struct {
		name, stderr string
		cfg          *config.Config
		hint         string
	}{
		{"requirement", "ModuleNotFoundError: No module named 'torch'", pip,
			"module torch is missing; install it with: pip install -r requirements.txt"},
		{"submodule", "ModuleNotFoundError: No module named 'sklearn.linear_model'", pip,
			"module sklearn is missing; install it with: pip install -r requirements.txt"},
		{"conda", "ModuleNotFoundError: No module named 'osgeo'", conda,
			"module osgeo is missing; install it with: conda env update --file conda.yaml"},
		{"runtime", "ModuleNotFoundError: No module named 'datatypes'", pip,
			"module datatypes is missing; install it with: pip install pixxel-clay"},
		{"runtime in a conda project", "ModuleNotFoundError: No module named 'clay'", conda,
			"module clay is missing; install it with: pip install pixxel-clay"},
		{"no build section", "ModuleNotFoundError: No module named 'torch'", &config.Config{},
			"module torch is missing; install it with: pip install -r requirements.txt"},
		{"other failure", "ValueError: input1 cannot be empty", pip, ""},
		{"a missing module that was not the error", "warning: No module named 'cupy'; using numpy\nTraceback (most recent call last):\nValueError: bad input", pip, ""},
		{"the last line of a traceback", "Traceback (most recent call last):\n  File \"block.py\", line 1\nModuleNotFoundError: No module named 'torch'\n", pip,
			"module torch is missing; install it with: pip install -r requirements.txt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.hint, missingModuleHint(c.stderr, c.cfg))
		})
	}
}

func TestTailBuffer_KeepsTheEnd(t *testing.T) {
	var b tailBuffer
	_, _ = b.Write(bytes.Repeat([]byte("x"), tailBufferSize))
	_, _ = b.Write([]byte("No module named 'torch'"))

	assert.Equal(t, tailBufferSize, b.Len())
	assert.True(t, strings.HasSuffix(b.String(), "No module named 'torch'"))
}

// fakeLocalProject writes a project whose entry.py prints its arguments, its
// folder and CALLBACK_ENDPOINT as JSON.
func fakeLocalProject(t *testing.T) string {
	t.Helper()
	if _, err := findPython(); err != nil {
		t.Skip("no python on PATH")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	files := map[string]string{
		"clay.yaml": "name: my-block\nversion: v0.1.0\n",
		"my_block/entry.py": `import json, os, sys
if "--fail" in sys.argv:
    import not_installed_pkg
print(json.dumps({"args": sys.argv[1:], "cwd": os.getcwd(), "callback": os.environ.get("CALLBACK_ENDPOINT")}))
`,
	}
	for name, body := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
	return dir
}

func TestLocalCommand_RunsEntryPyInThePackageFolderWithoutCallbacks(t *testing.T) {
	dir := fakeLocalProject(t)
	cfg, err := config.GetConfig(dir)
	require.NoError(t, err)

	cmd, err := localCommand(dir, cfg, []string{"--input", "text=hi"}, []string{"EXTRA=1"})
	require.NoError(t, err)
	stdout, err := cmd.Output()

	require.NoError(t, err)
	assert.JSONEq(t, `{"args": ["--input", "text=hi"], "cwd": "`+filepath.Join(dir, "my_block")+`", "callback": ""}`, string(stdout))
	assert.Contains(t, cmd.Env, "EXTRA=1")
}

func TestLocalRunEnv_PutsOutputsInTheRunFolder(t *testing.T) {
	env := localRunEnv("/run", "", nil)

	assert.Equal(t, []string{
		"LOCAL_ARTIFACT_DOWNLOAD_PATH=" + filepath.Join("/run", "downloaded"),
		"REMOTE_INPUT_PATH=" + filepath.Join("/run", "remote"),
		"REMOTE_OUTPUT_PATH=" + filepath.Join("/run", "outputs"),
		"OUTPUT_JSON_PATH=" + filepath.Join("/run", "outputs"),
	}, env)
}

func TestLocalRunEnv_PutsOutputsInTheOutputDir(t *testing.T) {
	env := localRunEnv("/run", "/out", nil)

	assert.Contains(t, env, "REMOTE_OUTPUT_PATH=/out")
	assert.Contains(t, env, "OUTPUT_JSON_PATH=/out")
}

func TestLocalRunEnv_UserEnvWinsOverTheOutputDir(t *testing.T) {
	dir := fakeLocalProject(t)
	cfg, err := config.GetConfig(dir)
	require.NoError(t, err)
	env := localRunEnv("/run", "/out", []string{"REMOTE_OUTPUT_PATH=s3://bucket/run"})

	cmd, err := localCommand(dir, cfg, nil, env)
	require.NoError(t, err)

	assert.Equal(t, "s3://bucket/run", lastEnvValue(cmd.Env, "REMOTE_OUTPUT_PATH"))
	assert.Equal(t, "/out", lastEnvValue(cmd.Env, "OUTPUT_JSON_PATH"))
}

// lastEnvValue is the value that the process gets: exec.Cmd keeps the last
// value of a key that comes more than once.
func lastEnvValue(env []string, key string) string {
	value := ""
	for _, entry := range env {
		if name, val, _ := strings.Cut(entry, "="); name == key {
			value = val
		}
	}
	return value
}

func TestLocalRunError_AMissingModuleGivesAHint(t *testing.T) {
	dir := fakeLocalProject(t)
	cfg, err := config.GetConfig(dir)
	require.NoError(t, err)

	cmd, err := localCommand(dir, cfg, []string{"--fail"}, nil)
	require.NoError(t, err)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = localRunError(cmd.Run(), stderr.String(), cfg)

	var cmdErr *docker.CommandError
	require.True(t, errors.As(err, &cmdErr))
	assert.Equal(t, 1, cmdErr.Err.ExitCode())
	assert.Equal(t, "module not_installed_pkg is missing; install it with: pip install -r requirements.txt", cmdErr.Hint)
}
