package cmd

import (
	"fmt"

	"github.com/rae/remote-agent-executor/internal/executor"
	"github.com/rae/remote-agent-executor/internal/inventory"
	mcpserver "github.com/rae/remote-agent-executor/internal/mcp"
	"github.com/rae/remote-agent-executor/internal/memory"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start RAE as an MCP server (for Gemini CLI, Claude, etc.)",
	Long: `Start RAE as a Model Context Protocol (MCP) server on stdio.

This allows AI agents like Gemini CLI or Claude Desktop to use RAE as a tool provider.
The AI can then autonomously discover hosts, check OS info, run commands, and learn patterns.

Configure in Gemini CLI (~/.gemini/settings.json):
  {
    "mcpServers": {
      "rae": {
        "command": "rae",
        "args": ["mcp", "-i", "/path/to/inventory.yaml"]
      }
    }
  }`,
	RunE: func(cmd *cobra.Command, args []string) error {
		inv, err := inventory.Load(inventoryFile)
		if err != nil {
			return fmt.Errorf("loading inventory: %w", err)
		}

		store, err := memory.Open(dbPath)
		if err != nil {
			return fmt.Errorf("opening memory store: %w", err)
		}
		defer store.Close()

		exec := executor.New(store, false)
		defer exec.Close()

		// Print to stderr so it doesn't interfere with MCP stdio protocol
		fmt.Fprintf(cmd.ErrOrStderr(), "RAE MCP Server started. Inventory: %s\n", inventoryFile)
		fmt.Fprintf(cmd.ErrOrStderr(), "Hosts: %v\n", inv.ListHostNames())
		fmt.Fprintf(cmd.ErrOrStderr(), "Tools: list_hosts, get_os_info, run_command, run_playbook,\n")
		fmt.Fprintf(cmd.ErrOrStderr(), "       get_host_facts, get_host_events, search_memory,\n")
		fmt.Fprintf(cmd.ErrOrStderr(), "       get_suggestions, get_anomalies, learn_intent\n\n")

		srv := mcpserver.New(inv, exec, store)
		return srv.Serve()
	},
}

func init() {
	rootCmd.AddCommand(mcpCmd)
}
