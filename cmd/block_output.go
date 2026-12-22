package cmd

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Masterminds/semver"
	"github.com/pixxelhq/clay/pkg/registry"
	"sigs.k8s.io/yaml"
)

const outputFlagUsage = "Output format: table, json or yaml (default: table in a terminal, json otherwise)"

var blockOutputFormat string

func resolveOutputFormat(flag string) (string, error) {
	switch flag {
	case "table", "json", "yaml":
		return flag, nil
	case "":
		if isTerminal(os.Stdout) {
			return "table", nil
		}
		return "json", nil
	}
	return "", fmt.Errorf("unknown output format %q\nhint: use -o table, -o json or -o yaml", flag)
}

func writeData(format string, v any) error {
	if format == "yaml" {
		return writeYAML(v)
	}
	return writePrettyJSON(v)
}

func writeYAML(v any) error {
	out, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("generate YAML: %w", err)
	}
	_, err = os.Stdout.Write(out)
	return err
}

func writeTable(rows [][]string) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	for _, row := range rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	return w.Flush()
}

func writeBlocksTable(versionHeader string, blocks registry.Blocks) error {
	sortForTable(blocks)
	rows := [][]string{{"NAME", versionHeader, "UPDATED"}}
	for _, b := range blocks {
		rows = append(rows, []string{b.Name, b.Version, b.UpdatedAt.Format(time.DateOnly)})
	}
	return writeTable(rows)
}

func writeVersionsTable(blocks registry.Blocks) error {
	sortForTable(blocks)
	rows := [][]string{{"VERSION", "UPDATED", "IMAGE"}}
	for _, b := range blocks {
		rows = append(rows, []string{b.Version, b.UpdatedAt.Format(time.DateOnly), b.DockerImage})
	}
	return writeTable(rows)
}

func writeBlockDetails(b *registry.Block) error {
	rows := [][]string{
		{"Name:", b.Name},
		{"Version:", b.Version},
		{"Type:", b.Type},
		{"Updated:", b.UpdatedAt.Format(time.DateOnly)},
		{"Image:", b.DockerImage},
	}
	if b.CatalogURL != "" {
		rows = append(rows, []string{"Catalog:", b.CatalogURL})
	}
	if err := writeTable(rows); err != nil {
		return err
	}
	fmt.Println()
	return writeYAML(map[string]any{"Specification": b.Specification})
}

func sortForTable(blocks registry.Blocks) {
	slices.SortFunc(blocks, func(a, b *registry.Block) int {
		return cmp.Or(
			strings.Compare(a.Name, b.Name),
			parseVersion(b.Version).Compare(parseVersion(a.Version)),
		)
	})
}

// parseVersion returns 0.0.0 for a version that is not semantic, so it sorts last.
func parseVersion(version string) *semver.Version {
	v, err := semver.NewVersion(version)
	if err != nil {
		return &semver.Version{}
	}
	return v
}
