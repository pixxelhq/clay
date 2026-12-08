package cmd

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pixxelhq/clay/pkg/docker"
)

// hostFilesDir is where clay run mounts the local files that inputs name.
const hostFilesDir = "/clay/host"

// runInputs turns the input flags of clay run into the block's
// arguments. For an image, local files are mounted read-only into the
// container, and the arguments name them by their path in the container. For
// --local, the arguments name them by their absolute path, because the block
// runs in its package folder.
type runInputs struct {
	local  bool
	args   []string
	mounts []docker.Mount
	stdin  bool
}

func newRunInputs(inputs []string, inputFile, inputURI string) (*runInputs, error) {
	return (&runInputs{}).add(inputs, inputFile, inputURI)
}

func newLocalRunInputs(inputs []string, inputFile, inputURI string) (*runInputs, error) {
	return (&runInputs{local: true}).add(inputs, inputFile, inputURI)
}

func (r *runInputs) add(inputs []string, inputFile, inputURI string) (*runInputs, error) {
	for _, input := range inputs {
		if input == "" {
			continue
		}
		value, err := r.inputValue(input)
		if err != nil {
			return nil, err
		}
		r.args = append(r.args, "--input", value)
	}
	if inputFile != "" {
		file, err := r.inputFileValue(inputFile)
		if err != nil {
			return nil, err
		}
		r.args = append(r.args, "--input-file", file)
	}
	if inputURI != "" {
		uri, err := r.inputFileValue(inputURI)
		if err != nil {
			return nil, err
		}
		r.args = append(r.args, "--input-uri", uri)
	}
	return r, nil
}

// inputValue mounts the local file of name=@file.json, and of name=value
// when the value is a local path, and returns the input with the container
// path. Other values, such as a path inside the image, are passed unchanged.
func (r *runInputs) inputValue(input string) (string, error) {
	name, value, ok := strings.Cut(input, "=")
	if !ok || isInputJSON(input) {
		return input, nil
	}
	if file, isFileRef := strings.CutPrefix(value, "@"); isFileRef && isLocalFile(file) {
		target, err := r.mount(file)
		return name + "=@" + target, err
	}
	if looksLikeLocalPath(value) {
		target, err := r.mount(value)
		return name + "=" + target, err
	}
	return input, nil
}

func (r *runInputs) inputFileValue(file string) (string, error) {
	if file == "-" {
		r.stdin = true
	}
	if !isLocalFile(file) {
		return file, nil
	}
	return r.mount(file)
}

// mount returns the path that the block reads hostPath at: a path in the
// container, or for --local the absolute path, which needs no mount.
func (r *runInputs) mount(hostPath string) (string, error) {
	source, err := filepath.Abs(hostPath)
	if err != nil {
		return "", err
	}
	if r.local {
		return source, nil
	}
	target := path.Join(hostFilesDir, strconv.Itoa(len(r.mounts)), filepath.Base(source))
	r.mounts = append(r.mounts, docker.Mount{Source: source, Target: target})
	return target, nil
}

// looksLikeLocalPath is true for a value that names an existing file or
// folder and has a folder or an extension in it, so that a plain word such
// as "positive" is never taken for a file of the same name.
func looksLikeLocalPath(value string) bool {
	if value == "" || strings.Contains(value, "://") {
		return false
	}
	if !strings.ContainsAny(value, `/\`) && filepath.Ext(value) == "" {
		return false
	}
	_, err := os.Stat(value)
	return err == nil
}

func isLocalFile(file string) bool {
	info, err := os.Stat(file)
	return err == nil && !info.IsDir()
}

// isInputJSON is true for the input JSON, a list or an object, which is
// passed to the block unchanged.
func isInputJSON(input string) bool {
	trimmed := strings.TrimSpace(input)
	return strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{")
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
