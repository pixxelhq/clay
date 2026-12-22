package cmd

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/MakeNowJust/heredoc"
	"github.com/pixxelhq/clay/pkg/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func newOutputTestRegistry(t *testing.T) (*recordedRegistryRequest, string) {
	t.Helper()
	published := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	block := func(name, version string) *registry.Block {
		return &registry.Block{
			ID: "1", Name: name, Kind: "block", Type: "ml", Version: version,
			DockerImage: "reg/" + name + ":" + version, CreatedAt: published, UpdatedAt: published,
		}
	}
	single := block("sentiment", "0.10.0")
	single.CatalogURL = "https://example.com/catalog.yaml"
	single.Specification = &registry.Specification{
		APIVersion: "0.0.1",
		Author:     "me",
		Inputs:     json.RawMessage(`[{"name":"text","default":"yes"}]`),
	}

	rec, server := newBlockRegistryServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/blocks":
			respondJSON(t, w, http.StatusOK, registry.RegistryResponse[registry.Blocks]{Data: registry.Blocks{block("sentiment", "0.10.0"), block("ndvi", "1.0.0")}})
		case "/v1/blocks/sentiment":
			respondJSON(t, w, http.StatusOK, registry.RegistryResponse[registry.Blocks]{Data: registry.Blocks{block("sentiment", "0.9.0"), block("sentiment", "old"), block("sentiment", "0.10.0")}})
		case "/v1/blocks/sentiment/versions/0.10.0":
			respondJSON(t, w, http.StatusOK, registry.RegistryResponse[*registry.Block]{Data: single})
		default:
			respondJSON(t, w, http.StatusNotFound, registry.RegistryResponse[any]{Error: "not found"})
		}
	})
	return rec, server.URL
}

func TestBlockOutput_Table(t *testing.T) {
	tests := map[string]struct {
		args []string
		want string
	}{
		"list sorts by name": {
			args: []string{"block", "list"},
			want: heredoc.Doc(`
				NAME        LATEST   UPDATED
				ndvi        1.0.0    2026-11-20
				sentiment   0.10.0   2026-11-20
			`),
		},
		"list -n puts the newest version first": {
			args: []string{"block", "list", "-n", "sentiment"},
			want: heredoc.Doc(`
				NAME        VERSION   UPDATED
				sentiment   0.10.0    2026-11-20
				sentiment   0.9.0     2026-11-20
				sentiment   old       2026-11-20
			`),
		},
		"list -n -v": {
			args: []string{"block", "list", "-n", "sentiment", "-v", "0.10.0"},
			want: heredoc.Doc(`
				NAME        VERSION   UPDATED
				sentiment   0.10.0    2026-11-20
			`),
		},
		"list -n with an unknown name": {
			args: []string{"block", "list", "-n", "nope"},
			want: "",
		},
		"describe": {
			args: []string{"block", "describe", "sentiment"},
			want: heredoc.Doc(`
				VERSION   UPDATED      IMAGE
				0.10.0    2026-11-20   reg/sentiment:0.10.0
				0.9.0     2026-11-20   reg/sentiment:0.9.0
				old       2026-11-20   reg/sentiment:old
			`),
		},
		"describe -v": {
			args: []string{"block", "describe", "sentiment", "-v", "0.10.0"},
			want: heredoc.Doc(`
				Name:      sentiment
				Version:   0.10.0
				Type:      ml
				Updated:   2026-11-20
				Image:     reg/sentiment:0.10.0
				Catalog:   https://example.com/catalog.yaml

				Specification:
				  apiVersion: 0.0.1
				  author: me
				  build: null
				  env: null
				  gpu: false
				  inputs:
				  - default: "yes"
				    name: text
				  outputs: null
				  parameters: null
				  tags: null
				  title: ""
			`),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, url := newOutputTestRegistry(t)

			out, err := runViaRoot(t, append(tt.args, "-o", "table", "--clay-registry", url)...)

			require.NoError(t, err)
			assert.Equal(t, tt.want, out)
		})
	}
}

func TestBlockOutput_JSONFieldsAndYAMLMatch(t *testing.T) {
	_, url := newOutputTestRegistry(t)
	args := []string{"block", "describe", "sentiment", "-v", "0.10.0", "--clay-registry", url}

	piped, err := runViaRoot(t, args...)
	require.NoError(t, err)
	asJSON, err := runViaRoot(t, append(args, "-o", "json")...)
	require.NoError(t, err)
	asYAML, err := runViaRoot(t, append(args, "-o", "yaml")...)
	require.NoError(t, err)

	assert.Equal(t, asJSON, piped)
	assert.JSONEq(t, `{
		"id": "1",
		"name": "sentiment",
		"kind": "block",
		"type": "ml",
		"version": "0.10.0",
		"docker_image": "reg/sentiment:0.10.0",
		"created_at": "2026-11-20T10:00:00Z",
		"updated_at": "2026-11-20T10:00:00Z",
		"catalog_url": "https://example.com/catalog.yaml",
		"specification": {
			"apiVersion": "0.0.1", "title": "", "author": "me", "tags": null, "parameters": null,
			"inputs": [{"name": "text", "default": "yes"}], "outputs": null, "build": null, "env": null, "gpu": false
		}
	}`, asJSON)
	fromYAML, err := yaml.YAMLToJSON([]byte(asYAML))
	require.NoError(t, err)
	assert.JSONEq(t, asJSON, string(fromYAML))
}

func TestBlockOutput_UnknownFormatStopsBeforeTheRequest(t *testing.T) {
	for _, args := range [][]string{{"block", "list"}, {"block", "describe", "sentiment"}} {
		rec, url := newOutputTestRegistry(t)

		_, err := runViaRoot(t, append(args, "-o", "xml", "--clay-registry", url)...)

		assert.EqualError(t, err, "unknown output format \"xml\"\nhint: use -o table, -o json or -o yaml")
		assert.Empty(t, rec.snapshot())
	}
}
