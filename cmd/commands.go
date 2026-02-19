package cmd

import (
	"fmt"
	"sync"

	"github.com/fatih/color"
	"github.com/rae/remote-agent-executor/internal/executor"
	"github.com/rae/remote-agent-executor/internal/inventory"
	"github.com/rae/remote-agent-executor/internal/memory"
	"github.com/rae/remote-agent-executor/internal/output"
	"github.com/rae/remote-agent-executor/internal/playbook"
	"github.com/spf13/cobra"
)

var pingCmd = &cobra.Command{
	Use:   "ping",
	Short: "Test SSH connectivity to all hosts in inventory",
	RunE: func(cmd *cobra.Command, args []string) error {
		inv, err := inventory.Load(inventoryFile)
		if err != nil {
			return fmt.Errorf("loading inventory: %w", err)
		}

		store, _ := memory.Open(dbPath)
		exec := executor.New(store, false)
		defer exec.Close()

		hosts, err := inv.GetHosts("all")
		if err != nil {
			return err
		}

		output.PrintBanner()
		fmt.Printf("Pinging %d hosts...\n\n", len(hosts))

		var wg sync.WaitGroup
		var mu sync.Mutex
		ok, failed := 0, 0

		for _, host := range hosts {
			wg.Add(1)
			go func(h *inventory.Host) {
				defer wg.Done()
				alive, dur, err := exec.PingHost(h)
				mu.Lock()
				defer mu.Unlock()
				if alive {
					color.Green("✓ %-20s %s (%dms)\n", h.Name, h.Address, dur.Milliseconds())
					ok++
				} else {
					color.Red("✗ %-20s %s — %v\n", h.Name, h.Address, err)
					failed++
				}
			}(host)
		}
		wg.Wait()

		fmt.Printf("\nResult: %d reachable, %d unreachable\n", ok, failed)
		return nil
	},
}

var execCmd = &cobra.Command{
	Use:   "exec [command]",
	Short: "Execute an ad-hoc command on remote hosts",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		hostPattern, _ := cmd.Flags().GetString("host")
		sudo, _ := cmd.Flags().GetBool("sudo")
		command := args[0]

		inv, err := inventory.Load(inventoryFile)
		if err != nil {
			return fmt.Errorf("loading inventory: %w", err)
		}

		hosts, err := inv.GetHosts(hostPattern)
		if err != nil {
			return err
		}

		store, _ := memory.Open(dbPath)
		exec := executor.New(store, false)
		defer exec.Close()

		output.PrintBanner()
		output.PrintTaskHeader(command)

		var wg sync.WaitGroup
		for _, host := range hosts {
			wg.Add(1)
			go func(h *inventory.Host) {
				defer wg.Done()
				result := exec.RunCommand(h, command, sudo, "")
				status := output.StatusOK
				if result.ExitCode != 0 || result.Error != nil {
					status = output.StatusFailed
				}
				output.PrintCommandOutput(h.Name, result.Stdout+result.Stderr, status)
				if result.Error != nil {
					output.PrintError("[%s] %v", h.Name, result.Error)
				}
			}(host)
		}
		wg.Wait()
		return nil
	},
}

var runCmd = &cobra.Command{
	Use:   "run [playbook.yaml]",
	Short: "Execute a playbook against inventory",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dryRun, _ := cmd.Flags().GetBool("dry-run")

		inv, err := inventory.Load(inventoryFile)
		if err != nil {
			return fmt.Errorf("loading inventory: %w", err)
		}

		pb, err := playbook.Load(args[0])
		if err != nil {
			return fmt.Errorf("loading playbook: %w", err)
		}

		store, _ := memory.Open(dbPath)
		exec := executor.New(store, dryRun)
		defer exec.Close()

		output.PrintBanner()
		exec.RunPlaybook(pb, inv)
		return nil
	},
}

var memoryCmd = &cobra.Command{
	Use:   "memory",
	Short: "Query and manage the event memory store",
}

var memoryShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show recent events from memory",
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		limit, _ := cmd.Flags().GetInt("limit")

		store, err := memory.Open(dbPath)
		if err != nil {
			return err
		}
		defer store.Close()

		events, err := store.GetEvents(host, limit)
		if err != nil {
			return err
		}

		if len(events) == 0 {
			fmt.Println("No events found.")
			return nil
		}

		fmt.Printf("%-4s %-20s %-10s %-8s %-19s %s\n", "ID", "HOST", "STATUS", "EXIT", "TIMESTAMP", "COMMAND")
		fmt.Println(string(make([]byte, 90)))
		for _, e := range events {
			statusColor := color.GreenString(string(e.Status))
			if e.Status == "failed" {
				statusColor = color.RedString(string(e.Status))
			}
			fmt.Printf("%-4d %-20s %-18s %-8d %-19s %s\n",
				e.ID, e.Host, statusColor, e.ExitCode,
				e.Timestamp.Format("2006-01-02 15:04:05"),
				truncateStr(e.Command, 50))
		}
		return nil
	},
}

var memorySearchCmd = &cobra.Command{
	Use:   "search [query]",
	Short: "Search events by keyword",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		store, err := memory.Open(dbPath)
		if err != nil {
			return err
		}
		defer store.Close()

		events, err := store.SearchEvents(args[0], host, 20)
		if err != nil {
			return err
		}

		fmt.Printf("Search results for '%s': %d found\n\n", args[0], len(events))
		for _, e := range events {
			fmt.Printf("[%s] %s | %s | %s\n",
				e.Timestamp.Format("2006-01-02 15:04"), e.Host, e.Status, e.Command)
			if e.UserInput != "" {
				color.Cyan("  User said: %s\n", e.UserInput)
			}
		}
		return nil
	},
}

var memorySuggestCmd = &cobra.Command{
	Use:   "suggest",
	Short: "Get ML-based command suggestions",
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		store, err := memory.Open(dbPath)
		if err != nil {
			return err
		}
		defer store.Close()

		freqs, err := store.GetCommandFrequency(host, 10)
		if err != nil {
			return err
		}

		if len(freqs) == 0 {
			fmt.Println("Not enough history to generate suggestions yet.")
			return nil
		}

		fmt.Printf("💡 Top commands for host '%s':\n\n", host)
		for i, cf := range freqs {
			fmt.Printf("  %2d. [%3dx] %s\n", i+1, cf.Frequency, cf.Command)
		}

		// Show learned intents
		intents, _ := store.GetIntents()
		if len(intents) > 0 {
			fmt.Printf("\n🧠 Learned intents (%d):\n\n", len(intents))
			for _, intent := range intents {
				fmt.Printf("  '%s'\n  → %s (OS: %s, used %d times, last: %s)\n\n",
					intent.Phrase, intent.Command, intent.HostOS,
					intent.Frequency, intent.LastUsed.Format("2006-01-02"))
			}
		}
		return nil
	},
}

var memoryStatsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show statistics for a host",
	RunE: func(cmd *cobra.Command, args []string) error {
		host, _ := cmd.Flags().GetString("host")
		if host == "" {
			return fmt.Errorf("--host is required")
		}
		store, err := memory.Open(dbPath)
		if err != nil {
			return err
		}
		defer store.Close()

		stats, err := store.GetStats(host)
		if err != nil {
			return err
		}

		fmt.Printf("📊 Stats for '%s':\n", host)
		fmt.Printf("  Total commands : %d\n", stats.Total)
		fmt.Printf("  Successful     : %d\n", stats.OKCount)
		fmt.Printf("  Failed         : %d\n", stats.FailedCount)
		fmt.Printf("  Avg duration   : %.0fms\n", stats.AvgDuration)
		if stats.Total > 0 {
			failRate := float64(stats.FailedCount) / float64(stats.Total) * 100
			fmt.Printf("  Failure rate   : %.1f%%\n", failRate)
		}
		return nil
	},
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func init() {
	// exec flags
	execCmd.Flags().StringP("host", "H", "all", "Host or group pattern")
	execCmd.Flags().Bool("sudo", false, "Run with sudo")

	// run flags
	runCmd.Flags().Bool("dry-run", false, "Preview tasks without executing")

	// memory subcommands
	memoryShowCmd.Flags().StringP("host", "H", "", "Filter by host name")
	memoryShowCmd.Flags().IntP("limit", "n", 20, "Number of events to show")
	memorySearchCmd.Flags().StringP("host", "H", "", "Filter by host name")
	memorySuggestCmd.Flags().StringP("host", "H", "", "Host name")
	memoryStatsCmd.Flags().StringP("host", "H", "", "Host name")

	memoryCmd.AddCommand(memoryShowCmd, memorySearchCmd, memorySuggestCmd, memoryStatsCmd)

	rootCmd.AddCommand(pingCmd, execCmd, runCmd, memoryCmd)
}
