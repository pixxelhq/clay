package docker

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/pixxelhq/clay/pkg/config"
	"sigs.k8s.io/yaml"
)

var (

	//go:embed templates/pip.tmpl
	pipTemplate string

	//go:embed templates/conda.tmpl
	condaTemplate string

	ClayVersion string
)

type dockerFileConfig struct {
	BaseImage      string
	PythonVersion  string
	UvVersion      string
	SrcCodeDir     string
	ClayVersion    string
	DependencyFile string
	AptGetPkgs     []string
	UseGdal        bool
}

var supportedPythonVersions = []string{"3.10", "3.11", "3.12"}

const defaultPythonVersion = "3.10"

const uvVersion = "0.13.7"

var pythonImages = map[string]string{
	"3.10": "python:3.10.22-slim-trixie",
	"3.11": "python:3.11.18-slim-trixie",
	"3.12": "python:3.12.16-slim-trixie",
}

// gdalImages are the base images for each build.python-version when gdal is
// true. The GDAL Python bindings in an OSGeo image are built for the system
// Python of its Ubuntu release, so each image has one Python version. No
// OSGeo Ubuntu image has Python 3.11, so gdal does not work with 3.11.
var gdalImages = map[string]string{
	"3.10": "ghcr.io/osgeo/gdal:ubuntu-small-3.8.5",  // Ubuntu 22.04
	"3.12": "ghcr.io/osgeo/gdal:ubuntu-small-3.12.4", // Ubuntu 24.04
}

// exactClayVersion matches a requirement such as pixxel-clay==1.5.0, also
// with a comment, or with the \ or --hash that a lockfile adds.
var exactClayVersion = regexp.MustCompile(`(?im)^\s*pixxel[-_.]clay\s*==\s*[0-9][0-9a-z.+!]*(\s+(#|\\|--hash=).*)?\s*$`)

// pinsClayVersion reports whether the requirements file, or the pip list of
// the conda file, sets one exact pixxel-clay version. A range or a marker does
// not count: it may allow a newer version, or install no pixxel-clay at all. A
// file that cannot be read sets no version; docker build reports it.
func pinsClayVersion(dependencyPath string, conda bool) bool {
	content, err := os.ReadFile(dependencyPath)
	if err != nil {
		return false
	}
	if conda {
		content = condaPipRequirements(content)
	}
	return exactClayVersion.Match(content)
}

// condaPipRequirements returns the pip list of a conda file, one requirement
// on each line, or nil when there is none.
func condaPipRequirements(condaFile []byte) []byte {
	var env struct {
		Dependencies []any `json:"dependencies"`
	}
	if err := yaml.Unmarshal(condaFile, &env); err != nil {
		return nil
	}
	var requirements []byte
	for _, dependency := range env.Dependencies {
		section, _ := dependency.(map[string]any)
		pip, _ := section["pip"].([]any)
		for _, requirement := range pip {
			requirements = fmt.Appendln(requirements, requirement)
		}
	}
	return requirements
}

func pythonVersion(v string) (string, error) {
	if v == "" {
		return defaultPythonVersion, nil
	}
	if !slices.Contains(supportedPythonVersions, v) {
		return "", fmt.Errorf("clay.yaml: build.python-version %q is not supported; use one of %s",
			v, strings.Join(supportedPythonVersions, ", "))
	}
	return v, nil
}

// CreateDockerFile writes the Dockerfile generated from cfg to
// outputDir/Dockerfile and returns its path.
func CreateDockerFile(projectDir, srcCodeDir, outputDir string, cfg *config.Config) (path string, err error) {
	path = filepath.Join(outputDir, "Dockerfile")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = cerr
		}
	}()

	if err := RenderDockerfile(f, projectDir, srcCodeDir, cfg); err != nil {
		return "", err
	}
	return path, nil
}

// RenderDockerfile writes the Dockerfile generated from cfg to w. Values from
// clay.yaml are written as is, without escaping. srcCodeDir is the block
// package, relative to projectDir.
func RenderDockerfile(w io.Writer, projectDir, srcCodeDir string, cfg *config.Config) error {
	if cfg.Bulid == nil {
		return errors.New("clay.yaml has no `build` section")
	}

	pyVersion, err := pythonVersion(cfg.Bulid.PythonVersion)
	if err != nil {
		return err
	}

	dc := &dockerFileConfig{
		BaseImage:      pythonImages[pyVersion],
		PythonVersion:  pyVersion,
		UvVersion:      uvVersion,
		ClayVersion:    ClayVersion,
		SrcCodeDir:     srcCodeDir,
		DependencyFile: cfg.Bulid.DependencyFile,
		AptGetPkgs:     cfg.Bulid.AptGetPkgs,
		UseGdal:        cfg.Bulid.Gdal,
	}

	// With conda, the conda environment gets python and gdal (see conda.tmpl),
	// so the base image does not change.
	if dc.UseGdal && !cfg.Bulid.Conda {
		image, ok := gdalImages[pyVersion]
		if !ok {
			return fmt.Errorf("clay.yaml: build.gdal is not supported with build.python-version %q, because no OSGeo GDAL image has Python %s.\n"+
				"To fix it, do one of these:\n"+
				"  - set build.conda: true (recommended) to install GDAL from conda for Python %s\n"+
				"  - set build.python-version to \"3.10\" or \"3.12\"\n"+
				"  - set build.gdal: false if the block does not import osgeo", pyVersion, pyVersion, pyVersion)
		}
		dc.BaseImage = image
	}

	dockerTemplate := pipTemplate
	if cfg.Bulid.Conda {
		dockerTemplate = condaTemplate
	}
	if pinsClayVersion(filepath.Join(projectDir, dc.DependencyFile), cfg.Bulid.Conda) {
		dc.ClayVersion = ""
	}

	funcMap := template.FuncMap{
		"join": func(list []string) string {
			return strings.Join(list, " ")
		},
	}

	tmpl, err := template.New("Dockerfile").Funcs(funcMap).Parse(dockerTemplate)
	if err != nil {
		return err
	}
	return tmpl.Execute(w, dc)
}

type BuildFlags struct {
	Secrets, BuildArgs, Platforms []string
	NoCache                       bool
}

func Build(buildtag, dockerfilePath string, bf BuildFlags) error {
	return runDocker(buildCommand(buildtag, dockerfilePath, bf), "docker build")
}

// runDocker streams the command's output and names the command if it fails.
func runDocker(cmd *exec.Cmd, name string) error {
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	cmd.Stderr = os.Stderr
	return commandError(name, cmd.Run(), "the "+name+" output above shows the cause")
}

// commandError names the failed command, so that users never see a bare
// "exit status 1".
func commandError(name string, err error, hint string) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return &CommandError{Name: name, Hint: hint, Err: exitErr}
}

func buildCommand(buildtag, dockerfilePath string, bf BuildFlags) *exec.Cmd {
	args := []string{}
	args = append(args, "build", "-t", buildtag, "-f", dockerfilePath, ".")

	if bf.NoCache {
		args = append(args, "--no-cache")
	}

	for _, secret := range bf.Secrets {
		args = append(args, "--secret", secret)
	}

	for _, buildArg := range bf.BuildArgs {
		args = append(args, "--build-arg", buildArg)
	}

	for _, p := range bf.Platforms {
		args = append(args, "--platform", p)
	}

	buildCmd := exec.Command("docker", args...)
	buildCmd.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")

	return buildCmd
}

var daemonCheckTimeout = 10 * time.Second

const (
	hintStartDocker = "make sure Docker is installed and running (start Docker Desktop, or the docker service on Linux)"
	hintDockerGroup = "on Linux, add your user to the docker group: https://docs.docker.com/engine/install/linux-postinstall/"
)

// CheckDaemon verifies that the current user can reach the Docker daemon. On
// failure it returns ErrDaemonUnavailable with Docker's message and a hint.
func CheckDaemon() error {
	ctx, cancel := context.WithTimeout(context.Background(), daemonCheckTimeout)
	defer cancel()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", "version")
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		return nil
	}

	cause := strings.TrimSpace(stderr.String())
	if ctx.Err() == context.DeadlineExceeded {
		cause = fmt.Sprintf("docker did not respond within %s", daemonCheckTimeout)
	} else if cause == "" {
		cause = err.Error()
	}
	hint := hintStartDocker
	if runtime.GOOS == "linux" && strings.Contains(strings.ToLower(cause), "permission denied") {
		hint = hintDockerGroup
	}
	return fmt.Errorf("%w: %s\nhint: %s", ErrDaemonUnavailable, cause, hint)
}

func Tag(source, target string) error {
	return runDocker(exec.Command("docker", "tag", source, target), "docker tag")
}

func Push(buildtag string) error {
	return runDocker(exec.Command("docker", "push", buildtag), "docker push")
}

func ImageExists(image string) error {
	if image == "" {
		return fmt.Errorf("build tag can't be empty")
	}

	inspectCmd := exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", image)
	var stderr bytes.Buffer
	inspectCmd.Stderr = &stderr

	err := inspectCmd.Run()
	if err == nil {
		return nil
	}
	dockerMessage := strings.TrimSpace(stderr.String())
	if strings.Contains(dockerMessage, "No such image") {
		return ErrDoesNotExists
	}
	if dockerMessage != "" {
		return fmt.Errorf("%w: %s", commandError("docker image inspect", err, ""), dockerMessage)
	}
	return commandError("docker image inspect", err, "")
}

// Mount is a host file or folder that the container reads at Target.
type Mount struct {
	Source, Target string
}

// option is the --mount value. Docker reads it as CSV, so a path with a
// comma is quoted.
func (m Mount) option() string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"type=bind", "source=" + m.Source, "target=" + m.Target, "readonly"})
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}

// RunOptions are the docker run settings that clay run sets.
type RunOptions struct {
	Env    []string
	Mounts []Mount
	// Stdin connects the terminal's stdin to the container.
	Stdin bool
	// OutputDir, when set, gets a copy of the block's output folder and an
	// outputs.json with the outputs that the block prints on stdout.
	OutputDir string
}

// ContainerOutputDir is where the block writes its outputs by default.
const ContainerOutputDir = "/tmp/clay/outputs"

func Run(image string, args []string, opts RunOptions, cfg *config.Config) error {
	fmt.Fprintf(os.Stderr, "🧐 Searching image %s \n", image)
	err := ImageExists(image)
	if errors.Is(err, ErrDoesNotExists) {
		return fmt.Errorf("image %s does not exist\nhint: build it with 'clay build', or pull it with 'docker pull'", image)
	}
	if err != nil {
		return fmt.Errorf("failed to look up image %s: %w\nhint: check that you can run 'docker images'", image, err)
	}

	container := ""
	if opts.OutputDir != "" {
		container = fmt.Sprintf("clay-run-%d", time.Now().UnixNano())
		defer removeContainer(container)
		// Ctrl-C reaches docker run too, which stops the container; clay waits
		// for it so that the container is removed.
		interrupts := make(chan os.Signal, 1)
		signal.Notify(interrupts, os.Interrupt)
		defer signal.Stop(interrupts)
	}

	runCmd := exec.Command("docker", append(buildDockerRunArgs(image, container, opts, cfg), args...)...)
	if opts.Stdin {
		runCmd.Stdin = os.Stdin
	}
	var outputs bytes.Buffer
	if container != "" {
		runCmd.Stdout = io.MultiWriter(os.Stdout, &outputs)
	}
	if err := runDocker(runCmd, "docker run"); err != nil || container == "" {
		return err
	}
	return saveOutputs(container, containerOutputDirs(opts.Env), opts.OutputDir, outputs.Bytes())
}

// buildDockerRunArgs names the container when the outputs are copied out
// after the run; otherwise Docker removes it when it stops.
func buildDockerRunArgs(image, container string, opts RunOptions, cfg *config.Config) []string {
	args := []string{"run", "--rm"}
	if container != "" {
		args = []string{"run", "--name", container}
	}
	if opts.Stdin {
		args = append(args, "-i")
	}
	if cfg.Gpu {
		args = append(args, "--gpus", "all")
	}
	for _, env := range opts.Env {
		args = append(args, "-e", env)
	}
	for _, m := range opts.Mounts {
		args = append(args, "--mount", m.option())
	}

	return append(args, image)
}

// saveOutputs writes outputs.json and copies the block's output folders. A
// block without output files has no folder, so there is nothing to copy.
func saveOutputs(container string, containerDirs []string, dir string, stdout []byte) error {
	if err := WriteOutputsJSON(dir, stdout, "the image may have an earlier clay runtime; update any pixxel-clay version in the requirements file, then rebuild it with 'clay build'"); err != nil {
		return err
	}
	for _, containerDir := range containerDirs {
		if err := copyFromContainer(container, containerDir, dir); err != nil {
			return err
		}
	}
	return nil
}

func copyFromContainer(container, containerDir, dir string) error {
	var stderr bytes.Buffer
	cp := exec.Command("docker", "cp", container+":"+containerDir+"/.", dir)
	cp.Stdout = io.Discard
	cp.Stderr = &stderr
	err := cp.Run()
	if err == nil || strings.Contains(stderr.String(), "Could not find the file") {
		return nil
	}
	return fmt.Errorf("%w: %s", commandError("docker cp", err, ""), strings.TrimSpace(stderr.String()))
}

// containerOutputDirs are the folders the runtime writes to: each output's
// spec.json under OUTPUT_JSON_PATH and its files under REMOTE_OUTPUT_PATH.
// Files uploaded to a URI such as s3:// are not copied.
func containerOutputDirs(env []string) []string {
	specDir := envValue(env, "OUTPUT_JSON_PATH", ContainerOutputDir)
	filesDir := envValue(env, "REMOTE_OUTPUT_PATH", ContainerOutputDir)
	if strings.Contains(filesDir, "://") || filesDir == specDir {
		return []string{specDir}
	}
	return []string{specDir, filesDir}
}

// envValue is the value of the last -e key=value flag for key. A flag
// without a value gives the fallback, so the copy never starts at "/".
func envValue(env []string, key, fallback string) string {
	value := fallback
	for _, entry := range env {
		if name, val, _ := strings.Cut(entry, "="); name == key && val != "" {
			value = val
		}
	}
	return value
}

// WriteOutputsJSON writes dir/outputs.json with the outputs JSON object that
// the block printed last on stdout. The error has the hint when that line is
// not an outputs JSON object.
func WriteOutputsJSON(dir string, stdout []byte, hint string) error {
	outputsJSON, err := outputsObject(stdout, hint)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create --output-dir: %w", err)
	}
	return os.WriteFile(filepath.Join(dir, "outputs.json"), outputsJSON, 0o644)
}

// lastLine is the JSON object that the block prints last on stdout, without
// lines that an older entry.py prints before it.
func lastLine(stdout []byte) []byte {
	lines := bytes.Split(bytes.TrimSpace(stdout), []byte("\n"))
	return append(lines[len(lines)-1], '\n')
}

// outputsObject is the outputs JSON object from the last stdout line. An
// earlier runtime prints log records on stdout instead.
func outputsObject(stdout []byte, hint string) ([]byte, error) {
	line := lastLine(stdout)
	var outputs map[string]json.RawMessage
	if json.Unmarshal(line, &outputs) != nil || isLogRecord(outputs) {
		return nil, errors.New("the block printed no outputs JSON on stdout\nhint: " + hint)
	}
	return line, nil
}

// isLogRecord matches the JSON log lines that earlier runtimes write to stdout.
func isLogRecord(object map[string]json.RawMessage) bool {
	for _, key := range []string{"level", "timestamp", "logger", "loc", "message"} {
		if _, ok := object[key]; !ok {
			return false
		}
	}
	return true
}

func removeContainer(container string) {
	_ = exec.Command("docker", "rm", "--force", container).Run()
}
