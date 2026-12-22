package cmd

import (
	"time"

	"github.com/MakeNowJust/heredoc"
	"github.com/pixxelhq/clay/pkg/registry"
	"github.com/spf13/cobra"
)

var (
	describeCmdVersion string
)

func DescribeBlockCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "describe <name>",
		Short: "Describe the block for the given name",
		Long: heredoc.Doc(`
		Describe the block for the given name from the Clay registry.
		If no version flag is provided, it will list all versions of the given block.
		Use --version to describe a specific version of the block.
		Prints a table in a terminal and JSON when piped; -o sets the format.
		`),
		Example: heredoc.Doc(`
			clay block describe my-block
			clay block describe my-block --version=0.0.1 -o yaml
		`),
		Args: cobra.ExactArgs(1),
		RunE: describeBlockCmd,
	}
	cmd.Flags().StringVar(&clayRegistryHost, "clay-registry", "", "Clay block registry URL (env: CLAY_REGISTRY_HOST)")
	cmd.Flags().StringVarP(&describeCmdVersion, "version", "v", "", "Specific version to describe (omit to list all versions)")
	cmd.Flags().StringVarP(&blockOutputFormat, "output", "o", "", outputFlagUsage)
	return cmd
}

func describeBlockCmd(_ *cobra.Command, args []string) error {
	blockName := args[0]

	format, err := resolveOutputFormat(blockOutputFormat)
	if err != nil {
		return err
	}
	host, err := resolveClayRegistryHost(clayRegistryHost)
	if err != nil {
		return err
	}
	r := registry.New(host, 5*time.Second)

	if describeCmdVersion != "" {
		block, err := r.GetBlockByNameAndVersion(blockName, describeCmdVersion)
		if err != nil {
			return err
		}
		if format == "table" {
			return writeBlockDetails(block)
		}
		return writeData(format, block)
	}

	blocks, err := r.GetBlockByName(blockName)
	if err != nil {
		return err
	}

	if format == "table" {
		return writeVersionsTable(blocks)
	}
	return writeData(format, blocks)
}
