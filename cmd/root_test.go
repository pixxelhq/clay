package cmd

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func executeRoot(t *testing.T, args ...string) error {
	t.Helper()
	RootCmd.SetArgs(args)
	t.Cleanup(func() { RootCmd.SetArgs(nil) })
	return RootCmd.Execute()
}

func TestRoot_MissingArgumentPointsAtHelp(t *testing.T) {
	err := executeRoot(t, "block", "describe")

	require.Error(t, err)
	assert.Equal(t, "accepts 1 arg(s), received 0\nhint: run 'clay block describe --help' to see its arguments", err.Error())
}

func TestRoot_UnknownFlagPointsAtHelp(t *testing.T) {
	err := executeRoot(t, "dockerfile", "--bogus")

	require.Error(t, err)
	assert.Equal(t, "unknown flag: --bogus\nhint: run 'clay dockerfile --help' to see the flags", err.Error())
}

// The completion command keeps the stdout it saw when cobra first created it,
// so this test runs `clay completion zsh` in a fresh test process.
func TestRoot_CompletionPrintsScript(t *testing.T) {
	if os.Getenv("CLAY_RUN_COMPLETION") == "1" {
		RootCmd.SetArgs([]string{"completion", "zsh"})
		if err := RootCmd.Execute(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}

	child := exec.Command(os.Args[0], "-test.run=^TestRoot_CompletionPrintsScript$")
	child.Env = append(os.Environ(), "CLAY_RUN_COMPLETION=1")
	out, err := child.Output()

	require.NoError(t, err)
	assert.Contains(t, string(out), "#compdef clay")
}
