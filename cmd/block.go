package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var clayRegistryHost string

func BlockCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "block <command>",
		Short: "Manage blocks in the Clay registry",
		Long:  "List, describe, and manage assets for blocks in the Clay registry.",
	}

	cmd.AddCommand(ListBlockRegistryCmd())
	cmd.AddCommand(DescribeBlockCmd())
	cmd.AddCommand(BlockAssetsCmd())

	return cmd
}

func resolveClayRegistryHost(flag string) (string, error) {
	host := strings.TrimSpace(flag)
	if host == "" {
		host = strings.TrimSpace(os.Getenv("CLAY_REGISTRY_HOST"))
	}
	if host == "" {
		return "", errors.New("no Clay registry URL given\nhint: pass --clay-registry <url> or set CLAY_REGISTRY_HOST")
	}
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	return strings.TrimSuffix(host, "/"), nil
}

func writePrettyJSON(v any) error {
	prettyJSON, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to generate pretty JSON: %w", err)
	}
	_, err = fmt.Println(string(prettyJSON))
	return err
}
