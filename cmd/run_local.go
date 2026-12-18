package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pixxelhq/clay/pkg/config"
	"github.com/pixxelhq/clay/pkg/docker"
)

// runLocal runs the block from the project code, without Docker.
func runLocal(projectDir string, cfg *config.Config, positional []string) error {
	if len(positional) > 0 && !strings.HasPrefix(positional[0], "-") {
		return fmt.Errorf("--local runs the code in this project, so it takes no image, got %q\nhint: drop --local to run an image", positional[0])
	}
	blockInputs, err := newLocalRunInputs(inputs, inputFile, inputURI)
	if err != nil {
		return err
	}
	// Inputs and outputs go to a folder of this run, so that runs at the same
	// time or by other users never share one. The image has its own /tmp.
	runDir, err := os.MkdirTemp("", "clay-local-run-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(runDir)
	// Ctrl-C reaches python too, which stops the block; clay waits for it so
	// that the run folder is removed.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	absOutputDir := ""
	if outputDir != "" {
		if absOutputDir, err = filepath.Abs(outputDir); err != nil {
			return err
		}
	}
	env := append(logFormatEnv(isTerminal(os.Stderr)), localRunEnv(runDir, absOutputDir, envVars)...)
	cmd, err := localCommand(projectDir, cfg, append(positional, blockInputs.args...), env)
	if err != nil {
		return err
	}
	if blockInputs.stdin {
		cmd.Stdin = os.Stdin
		if isTerminal(os.Stdin) {
			fmt.Fprintln(os.Stderr, "reading inputs from stdin; end with Ctrl-D (Ctrl-Z, then Enter, on Windows)")
		}
	}
	var stdout bytes.Buffer
	var stderr tailBuffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &stdout)
	cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)

	if err := cmd.Run(); err != nil {
		return localRunError(err, stderr.String(), cfg)
	}
	if absOutputDir == "" {
		return nil
	}
	return docker.WriteOutputsJSON(absOutputDir, stdout.Bytes(), "the Python environment may have an earlier clay runtime; run 'pip install --upgrade pixxel-clay'")
}

// localRunEnv puts inputs and outputs in runDir, or outputs in outputDir when
// it is set. The --env values come last, so they win, as in an image run.
func localRunEnv(runDir, outputDir string, envVars []string) []string {
	if outputDir == "" {
		outputDir = filepath.Join(runDir, "outputs")
	}
	env := []string{
		"LOCAL_ARTIFACT_DOWNLOAD_PATH=" + filepath.Join(runDir, "downloaded"),
		"REMOTE_INPUT_PATH=" + filepath.Join(runDir, "remote"),
		"REMOTE_OUTPUT_PATH=" + outputDir,
		"OUTPUT_JSON_PATH=" + outputDir,
	}
	return append(env, envVars...)
}

// localCommand is `python3 entry.py <args>` in the block's package folder,
// which is how the image runs the block (in /app). An empty CALLBACK_ENDPOINT
// turns the block's callbacks off.
func localCommand(projectDir string, cfg *config.Config, args, env []string) (*exec.Cmd, error) {
	pkg, err := packageDir(projectDir, cfg)
	if err != nil {
		return nil, err
	}
	python, err := findPython()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(python, append([]string{"entry.py"}, args...)...)
	cmd.Dir = filepath.Join(projectDir, pkg)
	cmd.Env = append(append(os.Environ(), "CALLBACK_ENDPOINT="), env...)
	return cmd, nil
}

func findPython() (string, error) {
	for _, name := range []string{"python3", "python"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("no python3 or python on PATH\nhint: activate the Python environment of the block, then install its requirements and pixxel-clay")
}

func localRunError(err error, stderr string, cfg *config.Config) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return fmt.Errorf("python entry.py failed: %w", err)
	}
	return &docker.CommandError{Name: "python entry.py", Hint: missingModuleHint(stderr, cfg), Err: exitErr}
}

var missingModule = regexp.MustCompile(`^ModuleNotFoundError: No module named '([^'.]+)`)

// missingModuleHint tells how to install a module that the block failed to
// import, or returns "" when the run ended with another error.
func missingModuleHint(stderr string, cfg *config.Config) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	match := missingModule.FindStringSubmatch(lines[len(lines)-1])
	if match == nil {
		return ""
	}
	module := match[1]
	install := "pip install -r requirements.txt"
	switch {
	case module == "clay" || module == "datatypes":
		// conda.yaml does not list pixxel-clay: the image installs it separately.
		install = "pip install pixxel-clay"
	case cfg.Bulid != nil && cfg.Bulid.Conda:
		install = "conda env update --file " + cfg.Bulid.DependencyFile
	case cfg.Bulid != nil && cfg.Bulid.DependencyFile != "":
		install = "pip install -r " + cfg.Bulid.DependencyFile
	}
	return fmt.Sprintf("module %s is missing; install it with: %s", module, install)
}

// tailBuffer keeps the last bytes written to it.
type tailBuffer struct{ bytes.Buffer }

const tailBufferSize = 64 << 10

func (t *tailBuffer) Write(p []byte) (int, error) {
	n, _ := t.Buffer.Write(p)
	if extra := t.Len() - tailBufferSize; extra > 0 {
		t.Next(extra)
	}
	return n, nil
}
