package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pixxelhq/clay/pkg/docker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func inTempDir(t *testing.T, files ...string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, f := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), []byte("{}"), 0o644))
	}
	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(wd) })
	return dir
}

func TestNewRunInputs_PassesValuesThatAreNotLocalFiles(t *testing.T) {
	inTempDir(t, "positive")
	legacy := `[{"name":"text","value":"./scene.tif"}]`

	r, err := newRunInputs([]string{
		"text=I love it", "label=positive", "image=s3://bucket/scene.tif", "id=1.5",
		`image.properties.bands=["B4"]`, "missing=@nowhere.json", legacy, "",
	}, "", "s3://bucket/in.json")

	require.NoError(t, err)
	assert.Equal(t, []string{
		"--input", "text=I love it", "--input", "label=positive", "--input", "image=s3://bucket/scene.tif",
		"--input", "id=1.5", "--input", `image.properties.bands=["B4"]`, "--input", "missing=@nowhere.json",
		"--input", legacy, "--input-uri", "s3://bucket/in.json",
	}, r.args)
	assert.Empty(t, r.mounts)
	assert.False(t, r.stdin)
}

func TestNewRunInputs_MountsLocalFilesReadOnly(t *testing.T) {
	dir := inTempDir(t, "scene.tif", "image.json", "in.json")

	r, err := newRunInputs([]string{"image=./scene.tif", "meta=@image.json"}, "in.json", "")
	require.NoError(t, err)
	byURI, err := newRunInputs(nil, "", "in.json")
	require.NoError(t, err)

	assert.Equal(t, []string{"--input-uri", "/clay/host/0/in.json"}, byURI.args)
	assert.Equal(t, []string{
		"--input", "image=/clay/host/0/scene.tif",
		"--input", "meta=@/clay/host/1/image.json",
		"--input-file", "/clay/host/2/in.json",
	}, r.args)
	assert.Equal(t, []docker.Mount{
		{Source: filepath.Join(dir, "scene.tif"), Target: "/clay/host/0/scene.tif"},
		{Source: filepath.Join(dir, "image.json"), Target: "/clay/host/1/image.json"},
		{Source: filepath.Join(dir, "in.json"), Target: "/clay/host/2/in.json"},
	}, r.mounts)
}

func TestNewRunInputs_PassesAnInputJSONObjectUnchanged(t *testing.T) {
	inTempDir(t, "scene.tif")
	object := `{"text":"a=b","image":"./scene.tif"}`

	r, err := newRunInputs([]string{object}, "", "")

	require.NoError(t, err)
	assert.Equal(t, []string{"--input", object}, r.args)
	assert.Empty(t, r.mounts)
}

func TestNewRunInputs_SkipsAnEmptyInput(t *testing.T) {
	r, err := newRunInputs([]string{""}, "", "")

	require.NoError(t, err)
	assert.Empty(t, r.args)
}

func TestNewRunInputs_StdinAndRemoteInputFiles(t *testing.T) {
	inTempDir(t)

	fromStdin, err := newRunInputs(nil, "-", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"--input-file", "-"}, fromStdin.args)
	assert.True(t, fromStdin.stdin)

	fromStdinByURI, err := newRunInputs(nil, "", "-")
	require.NoError(t, err)
	assert.Equal(t, []string{"--input-uri", "-"}, fromStdinByURI.args)
	assert.True(t, fromStdinByURI.stdin)

	remote, err := newRunInputs(nil, "s3://bucket/in.json", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"--input-file", "s3://bucket/in.json"}, remote.args)
	assert.False(t, remote.stdin)
	assert.Empty(t, remote.mounts)
}

func TestRunCmd_InputFileAndInputURICannotBeCombined(t *testing.T) {
	t.Cleanup(func() { inputFile, inputURI = "", "" })
	cmd := runDockerImageCmd()
	cmd.SetArgs([]string{"--input-file", "a.json", "--input-uri", "b.json"})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "[input-file input-uri] were all set")
}

func TestIsTerminal_IsFalseForAPipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })

	assert.False(t, isTerminal(r))
}
