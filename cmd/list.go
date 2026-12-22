package cmd

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/MakeNowJust/heredoc"
	"github.com/pixxelhq/clay/pkg/registry"
	"github.com/spf13/cobra"
)

var (
	name    string
	version string
)

func ListBlockRegistryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List blocks in the Clay registry",
		Long: heredoc.Doc(`
		List blocks from the Clay registry.
		If no flags are provided, it will list all the latest blocks.
		Use --name to list all versions of a specific block.
		Use --name with --version to list a specific version.
		Prints a table in a terminal and JSON when piped; -o sets the format.
		`),
		Example: heredoc.Doc(`
			clay block list
			clay block list --name=my-block --version=0.0.1
			clay block list -o json | jq -r '.[].name'
		`),
		RunE: listBlockRegistryCmd,
	}

	cmd.Flags().StringVar(&clayRegistryHost, "clay-registry", "", "Clay block registry URL (env: CLAY_REGISTRY_HOST)")
	cmd.Flags().StringVarP(&name, "name", "n", "", "Name of block")
	cmd.Flags().StringVarP(&version, "version", "v", "", "Version of the block")
	cmd.Flags().StringVarP(&blockOutputFormat, "output", "o", "", outputFlagUsage)
	return cmd
}

func listBlockRegistryCmd(_ *cobra.Command, _ []string) error {
	format, err := resolveOutputFormat(blockOutputFormat)
	if err != nil {
		return err
	}
	host, err := resolveClayRegistryHost(clayRegistryHost)
	if err != nil {
		return err
	}
	r := registry.New(host, 5*time.Second)

	if name != "" && version != "" {
		block, err := r.GetBlockByNameAndVersion(name, version)
		if err != nil {
			return err
		}
		if format == "table" {
			return writeBlocksTable("VERSION", registry.Blocks{block})
		}
		return writeData(format, block)
	}

	var blocks registry.Blocks
	if name != "" {
		blocks, err = r.GetBlockByName(name)
		if errors.Is(err, registry.ErrNotFound) {
			blocks, err = registry.Blocks{}, nil
		}
	} else {
		blocks, err = r.ListBlocks()
	}
	if err != nil {
		return err
	}

	if format != "table" {
		return writeData(format, blocks)
	}
	if len(blocks) == 0 {
		fmt.Fprintln(os.Stderr, "No blocks found")
		return nil
	}
	if name != "" {
		return writeBlocksTable("VERSION", blocks)
	}
	return writeBlocksTable("LATEST", blocks)
}
