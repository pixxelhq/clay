package cmd

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pixxelhq/clay/pkg/registry"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDescribeBlockCmd_Metadata(t *testing.T) {
	cmd, _, err := RootCmd.Find([]string{"block", "describe"})
	require.NoError(t, err)

	assert.Equal(t, "describe <name>", cmd.Use)
	assert.NotNil(t, cmd.RunE)
	assert.NotNil(t, cmd.Args)
	regFlag := cmd.Flags().Lookup("clay-registry")
	require.NotNil(t, regFlag)
	assert.Contains(t, regFlag.Usage, "CLAY_REGISTRY_HOST")
	assert.NotContains(t, regFlag.Annotations, cobra.BashCompOneRequiredFlag)
	assert.NotNil(t, cmd.Flags().Lookup("version"))
	assert.NotNil(t, cmd.Flags().ShorthandLookup("v"))
}

func TestDescribeBlock_ArgValidation(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantContains []string
	}{
		{
			name:         "missing block name",
			args:         []string{"block", "describe"},
			wantContains: []string{"1 arg(s)", "received 0", "clay block describe --help"},
		},
		{
			name:         "too many positional args",
			args:         []string{"block", "describe", "a", "b"},
			wantContains: []string{"1 arg(s)", "received 2", "clay block describe --help"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runViaRoot(t, tt.args...)

			require.Error(t, err)
			for _, sub := range tt.wantContains {
				assert.Contains(t, err.Error(), sub)
			}
			assert.Empty(t, out)
		})
	}
}

func TestDescribeBlock_QueriesAndFormatting(t *testing.T) {
	versions := registry.Blocks{
		{ID: "2", Name: "ndvi", Kind: "block", Type: "processing", Version: "0.2.0", DockerImage: "reg/ndvi:0.2.0"},
		{ID: "1", Name: "ndvi", Kind: "block", Type: "processing", Version: "0.1.0", DockerImage: "reg/ndvi:0.1.0"},
	}
	single := registry.Block{
		ID:          "2",
		Name:        "ndvi",
		Kind:        "block",
		Type:        "processing",
		Version:     "0.2.0",
		DockerImage: "reg/ndvi:0.2.0",
	}

	tests := []struct {
		name        string
		makeArgs    func(serverURL string) []string
		wantRequest string
		verifyOut   func(t *testing.T, out string)
	}{
		{
			name: "all versions when --version is omitted",
			makeArgs: func(serverURL string) []string {
				return []string{"block", "describe", "ndvi", "--clay-registry", serverURL}
			},
			wantRequest: "GET /v1/blocks/ndvi",
			verifyOut:   func(t *testing.T, out string) { assertIndentedJSON(t, out, "\n    \"id\"", versions) },
		},
		{
			name: "specific version via --version",
			makeArgs: func(serverURL string) []string {
				return []string{"block", "describe", "ndvi", "--clay-registry", serverURL, "--version", "0.2.0"}
			},
			wantRequest: "GET /v1/blocks/ndvi/versions/0.2.0",
			verifyOut:   func(t *testing.T, out string) { assertIndentedJSON(t, out, "\n  \"id\"", single) },
		},
		{
			name: "specific version via -v shorthand",
			makeArgs: func(serverURL string) []string {
				return []string{"block", "describe", "ndvi", "--clay-registry", serverURL, "-v", "0.2.0"}
			},
			wantRequest: "GET /v1/blocks/ndvi/versions/0.2.0",
			verifyOut:   func(t *testing.T, out string) { assertIndentedJSON(t, out, "\n  \"id\"", single) },
		},
		{
			name: "-v with a leading v finds the stored version",
			makeArgs: func(serverURL string) []string {
				return []string{"block", "describe", "ndvi", "--clay-registry", serverURL, "-v", "v0.2.0"}
			},
			wantRequest: "GET /v1/blocks/ndvi/versions/0.2.0",
			verifyOut:   func(t *testing.T, out string) { assertIndentedJSON(t, out, "\n  \"id\"", single) },
		},
		{
			name: "-v with a short version finds the stored version",
			makeArgs: func(serverURL string) []string {
				return []string{"block", "describe", "ndvi", "--clay-registry", serverURL, "-v", "0.2"}
			},
			wantRequest: "GET /v1/blocks/ndvi/versions/0.2.0",
			verifyOut:   func(t *testing.T, out string) { assertIndentedJSON(t, out, "\n  \"id\"", single) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, server := newBlockRegistryServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/blocks/ndvi":
					respondJSON(t, w, http.StatusOK, registry.RegistryResponse[registry.Blocks]{Data: versions})
				case "/v1/blocks/ndvi/versions/0.2.0":
					respondJSON(t, w, http.StatusOK, registry.RegistryResponse[registry.Block]{Data: single})
				default:
					respondJSON(t, w, http.StatusNotFound, registry.RegistryResponse[any]{Error: "not found"})
				}
			})

			out, err := runViaRoot(t, tt.makeArgs(server.URL)...)

			require.NoError(t, err)
			assert.Equal(t, []string{tt.wantRequest}, rec.snapshot())
			tt.verifyOut(t, out)
		})
	}
}

func TestDescribeBlock_RegistryHostEnvAndEdgeCases(t *testing.T) {
	single := registry.Block{ID: "2", Name: "ndvi", Version: "0.2.0", DockerImage: "reg/ndvi:0.2.0"}
	assertRegistryHostEnvBehavior(t, []string{"block", "describe", "ndvi", "--version", "0.2.0"}, "GET /v1/blocks/ndvi/versions/0.2.0", single)
}

func TestDescribeBlock_ServerErrorsPropagate(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "all versions", args: []string{"ndvi"}},
		{name: "specific version", args: []string{"ndvi", "--version", "0.2.0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, server := newBlockRegistryServer(t, func(w http.ResponseWriter, _ *http.Request) {
				respondJSON(t, w, http.StatusInternalServerError, registry.RegistryResponse[any]{Error: "something went wrong"})
			})

			args := append([]string{"block", "describe"}, tc.args...)
			args = append(args, "--clay-registry", server.URL)
			out, err := runViaRoot(t, args...)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "something went wrong")
			assert.Empty(t, out)
		})
	}
}

func TestDescribeBlock_NotFound(t *testing.T) {
	notFound := func(t *testing.T, w http.ResponseWriter) {
		respondJSON(t, w, http.StatusNotFound, registry.RegistryResponse[any]{Error: "not found"})
	}
	emptyList := func(t *testing.T, w http.ResponseWriter) {
		respondJSON(t, w, http.StatusOK, registry.RegistryResponse[registry.Blocks]{Data: registry.Blocks{}})
	}
	cases := []struct {
		name    string
		args    []string
		respond func(t *testing.T, w http.ResponseWriter)
		wantErr string
	}{
		{name: "unknown block", args: []string{"nope"}, respond: notFound, wantErr: `block "nope" not found`},
		{name: "unknown block from a registry that answers with an empty list", args: []string{"nope"}, respond: emptyList, wantErr: `block "nope" not found`},
		{name: "unknown version", args: []string{"ndvi", "-v", "9.9.9"}, respond: notFound, wantErr: `version 9.9.9 of block "ndvi" not found`},
		{name: "latest of an unknown block", args: []string{"nope", "-v", "latest"}, respond: notFound, wantErr: `block "nope" not found`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, server := newBlockRegistryServer(t, func(w http.ResponseWriter, _ *http.Request) { tc.respond(t, w) })

			args := append([]string{"block", "describe"}, tc.args...)
			out, err := runViaRoot(t, append(args, "--clay-registry", server.URL)...)

			require.Error(t, err)
			assert.Equal(t, tc.wantErr, err.Error())
			assert.ErrorIs(t, err, registry.ErrNotFound)
			assert.Empty(t, out)
		})
	}
}

func TestBlockLookups_A404WithoutARegistryErrorIsNotFromARegistry(t *testing.T) {
	for _, args := range [][]string{
		{"block", "list", "-n", "ndvi"},
		{"block", "describe", "ndvi"},
		{"block", "describe", "ndvi", "-v", "0.0.1"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			_, server := newBlockRegistryServer(t, func(w http.ResponseWriter, _ *http.Request) {
				respondJSON(t, w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			})

			out, err := runViaRoot(t, append(args, "--clay-registry", server.URL)...)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "is not from a Clay registry (HTTP 404)")
			assert.NotErrorIs(t, err, registry.ErrNotFound)
			assert.Empty(t, out)
		})
	}
}
