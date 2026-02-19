package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	inventoryFile string
	dbPath        string
	verbose       bool
)

var rootCmd = &cobra.Command{
	Use:   "rae",
	Short: "Remote Agent Executor — AI-powered remote command execution",
	Long: `
 ██████╗  █████╗ ███████╗
 ██╔══██╗██╔══██╗██╔════╝
 ██████╔╝███████║█████╗  
 ██╔══██╗██╔══██║██╔══╝  
 ██║  ██║██║  ██║███████╗
 ╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝

RAE (Remote Agent Executor) — Execute commands on remote machines via SSH.
Integrates with AI agents (Gemini CLI, Claude) via MCP protocol.
Learns from your command patterns using built-in ML engine.`,
}

// Execute runs the root command
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&inventoryFile, "inventory", "i", "inventory.yaml", "Path to inventory file")
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", "", "Path to SQLite database (default: ~/.rae/rae.db)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Verbose output")
}
