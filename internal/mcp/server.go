package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/rae/remote-agent-executor/internal/executor"
	"github.com/rae/remote-agent-executor/internal/inventory"
	"github.com/rae/remote-agent-executor/internal/memory"
	"github.com/rae/remote-agent-executor/internal/ml"
	"github.com/rae/remote-agent-executor/internal/playbook"
)

// Server is the RAE MCP server
type Server struct {
	inv     *inventory.Inventory
	exec    *executor.Executor
	store   *memory.Store
	pattern *ml.PatternEngine
	nlp     *ml.NLPEngine
}

// New creates a new MCP server
func New(inv *inventory.Inventory, exec *executor.Executor, store *memory.Store) *Server {
	s := &Server{
		inv:     inv,
		exec:    exec,
		store:   store,
		pattern: ml.NewPatternEngine(store),
		nlp:     ml.NewNLPEngine(),
	}
	s.reloadIntents()
	return s
}

func (s *Server) reloadIntents() {
	intents, err := s.store.GetIntents()
	if err != nil || len(intents) == 0 {
		return
	}
	var phrases, commands, hostOSes []string
	var freqs []int
	for _, i := range intents {
		phrases = append(phrases, i.Phrase)
		commands = append(commands, i.Command)
		hostOSes = append(hostOSes, i.HostOS)
		freqs = append(freqs, i.Frequency)
	}
	s.nlp.LoadIntents(phrases, commands, hostOSes, freqs)
}

// Serve starts the MCP server on stdio
func (s *Server) Serve() error {
	srv := server.NewMCPServer(
		"RAE - Remote Agent Executor",
		"0.1.0",
		server.WithToolCapabilities(true),
	)

	s.registerListHosts(srv)
	s.registerGetOSInfo(srv)
	s.registerRunCommand(srv)
	s.registerRunPlaybook(srv)
	s.registerGetHostFacts(srv)
	s.registerGetHostEvents(srv)
	s.registerSearchMemory(srv)
	s.registerGetSuggestions(srv)
	s.registerGetAnomalies(srv)
	s.registerLearnIntent(srv)

	return server.ServeStdio(srv)
}

// --- Tool: list_hosts ---
func (s *Server) registerListHosts(srv *server.MCPServer) {
	tool := mcp.NewTool("list_hosts",
		mcp.WithDescription("List all hosts in the inventory. Optionally filter by group name."),
		mcp.WithString("group", mcp.Description("Optional group name to filter hosts")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		groupStr := req.GetString("group", "")
		hosts, err := s.inv.GetHosts(groupStr)
		if err != nil {
			hosts, _ = s.inv.GetHosts("all")
		}

		type hostInfo struct {
			Name    string `json:"name"`
			Address string `json:"address"`
			User    string `json:"user"`
			Port    int    `json:"port"`
		}
		var result []hostInfo
		for _, h := range hosts {
			result = append(result, hostInfo{Name: h.Name, Address: h.Address, User: h.User, Port: h.Port})
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		groups := s.inv.ListGroups()
		text := fmt.Sprintf("Hosts (%d):\n%s\n\nGroups: %s", len(result), string(data), strings.Join(groups, ", "))
		return mcp.NewToolResultText(text), nil
	})
}

// --- Tool: get_os_info ---
func (s *Server) registerGetOSInfo(srv *server.MCPServer) {
	tool := mcp.NewTool("get_os_info",
		mcp.WithDescription("Get OS information from a remote host (uname, OS release, hostname)."),
		mcp.WithString("host", mcp.Required(), mcp.Description("Host name from inventory")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName, err := req.RequireString("host")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		hosts, err := s.inv.GetHosts(hostName)
		if err != nil || len(hosts) == 0 {
			return mcp.NewToolResultError(fmt.Sprintf("host not found: %s", hostName)), nil
		}
		info, err := s.exec.GetOSInfo(hosts[0])
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(info, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("OS Info for %s:\n%s", hostName, string(data))), nil
	})
}

// --- Tool: run_command ---
func (s *Server) registerRunCommand(srv *server.MCPServer) {
	tool := mcp.NewTool("run_command",
		mcp.WithDescription("Execute a shell command on a remote host. Returns stdout, stderr, and exit code."),
		mcp.WithString("host", mcp.Required(), mcp.Description("Host name from inventory")),
		mcp.WithString("command", mcp.Required(), mcp.Description("Shell command to execute")),
		mcp.WithBoolean("sudo", mcp.Description("Run with sudo (default: false)")),
		mcp.WithString("user_intent", mcp.Description("Original user request in natural language (for memory learning)")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName, err := req.RequireString("host")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		command, err := req.RequireString("command")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		sudo := req.GetBool("sudo", false)
		userIntent := req.GetString("user_intent", "")

		hosts, err := s.inv.GetHosts(hostName)
		if err != nil || len(hosts) == 0 {
			return mcp.NewToolResultError(fmt.Sprintf("host not found: %s", hostName)), nil
		}

		result := s.exec.RunCommand(hosts[0], command, sudo, userIntent)

		// Learn intent if user_intent provided and command succeeded
		if userIntent != "" && result.ExitCode == 0 {
			osInfo, _ := s.exec.GetOSInfo(hosts[0])
			hostOS := osInfo["id"]
			s.store.UpsertIntent(userIntent, command, hostOS)
			s.reloadIntents()
		}

		status := "success"
		if result.ExitCode != 0 || result.Error != nil {
			status = "failed"
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Host: %s\nCommand: %s\nStatus: %s\nExit Code: %d\n",
			hostName, command, status, result.ExitCode))
		if result.Stdout != "" {
			sb.WriteString(fmt.Sprintf("\nSTDOUT:\n%s", result.Stdout))
		}
		if result.Stderr != "" {
			sb.WriteString(fmt.Sprintf("\nSTDERR:\n%s", result.Stderr))
		}
		if result.Error != nil {
			sb.WriteString(fmt.Sprintf("\nERROR: %s", result.Error.Error()))
		}

		if result.ExitCode != 0 {
			return mcp.NewToolResultError(sb.String()), nil
		}
		return mcp.NewToolResultText(sb.String()), nil
	})
}

// --- Tool: run_playbook ---
func (s *Server) registerRunPlaybook(srv *server.MCPServer) {
	tool := mcp.NewTool("run_playbook",
		mcp.WithDescription("Execute a YAML playbook file against hosts in the inventory."),
		mcp.WithString("playbook_file", mcp.Required(), mcp.Description("Path to the playbook YAML file")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		pbFile, err := req.RequireString("playbook_file")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		pb, err := playbook.Load(pbFile)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("loading playbook: %s", err.Error())), nil
		}
		recaps := s.exec.RunPlaybook(pb, s.inv)

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Playbook '%s' completed.\n\nPlay Recap:\n", pbFile))
		for _, r := range recaps {
			sb.WriteString(fmt.Sprintf("  %-20s: ok=%-4d changed=%-4d failed=%-4d skipped=%-4d\n",
				r.Host, r.OK, r.Changed, r.Failed, r.Skipped))
		}
		return mcp.NewToolResultText(sb.String()), nil
	})
}

// --- Tool: get_host_facts ---
func (s *Server) registerGetHostFacts(srv *server.MCPServer) {
	tool := mcp.NewTool("get_host_facts",
		mcp.WithDescription("Get comprehensive host facts: OS, CPU, memory, disk, uptime."),
		mcp.WithString("host", mcp.Required(), mcp.Description("Host name from inventory")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName, err := req.RequireString("host")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		hosts, err := s.inv.GetHosts(hostName)
		if err != nil || len(hosts) == 0 {
			return mcp.NewToolResultError(fmt.Sprintf("host not found: %s", hostName)), nil
		}
		facts, err := s.exec.GetHostFacts(hosts[0])
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(facts, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Host Facts for %s:\n%s", hostName, string(data))), nil
	})
}

// --- Tool: get_host_events ---
func (s *Server) registerGetHostEvents(srv *server.MCPServer) {
	tool := mcp.NewTool("get_host_events",
		mcp.WithDescription("Retrieve command execution history for a host from memory."),
		mcp.WithString("host", mcp.Description("Host name (empty = all hosts)")),
		mcp.WithNumber("limit", mcp.Description("Max number of events to return (default: 20)")),
		mcp.WithString("since", mcp.Description("ISO8601 timestamp to filter events after")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName := req.GetString("host", "")
		limit := req.GetInt("limit", 20)
		sinceStr := req.GetString("since", "")

		var events []*memory.Event
		var err error

		if sinceStr != "" {
			since, parseErr := time.Parse(time.RFC3339, sinceStr)
			if parseErr == nil {
				events, err = s.store.GetEventsSince(hostName, since, limit)
			}
		}
		if events == nil {
			events, err = s.store.GetEvents(hostName, limit)
		}
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		data, _ := json.MarshalIndent(events, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Events (%d):\n%s", len(events), string(data))), nil
	})
}

// --- Tool: search_memory ---
func (s *Server) registerSearchMemory(srv *server.MCPServer) {
	tool := mcp.NewTool("search_memory",
		mcp.WithDescription("Search command history using keyword or natural language query."),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query (keyword or natural language)")),
		mcp.WithString("host", mcp.Description("Optional host filter")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query, err := req.RequireString("query")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		hostName := req.GetString("host", "")

		events, err := s.store.SearchEvents(query, hostName, 20)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		matches := s.nlp.Match(query, "", 3)
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Search results for '%s':\n", query))

		if len(matches) > 0 {
			sb.WriteString("\n🧠 Related learned intents:\n")
			for _, m := range matches {
				sb.WriteString(fmt.Sprintf("  - '%s' → %s (similarity: %.2f, used %d times)\n",
					m.Phrase, m.Command, m.Similarity, m.Frequency))
			}
		}

		if len(events) > 0 {
			sb.WriteString(fmt.Sprintf("\n📋 Matching events (%d):\n", len(events)))
			for _, e := range events {
				sb.WriteString(fmt.Sprintf("  [%s] %s | %s | %s\n",
					e.Timestamp.Format("2006-01-02 15:04"), e.Host, e.Status, truncate(e.Command, 60)))
			}
		} else {
			sb.WriteString("\nNo matching events found in history.\n")
		}
		return mcp.NewToolResultText(sb.String()), nil
	})
}

// --- Tool: get_suggestions ---
func (s *Server) registerGetSuggestions(srv *server.MCPServer) {
	tool := mcp.NewTool("get_suggestions",
		mcp.WithDescription("Get AI-powered command suggestions based on patterns and user intent."),
		mcp.WithString("host", mcp.Description("Host name to get suggestions for")),
		mcp.WithString("intent", mcp.Description("Natural language description of what you want to do")),
		mcp.WithString("last_command", mcp.Description("Last command executed (for sequence suggestions)")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName := req.GetString("host", "")
		intent := req.GetString("intent", "")
		lastCmd := req.GetString("last_command", "")

		var sb strings.Builder
		sb.WriteString("💡 Command Suggestions:\n\n")

		if intent != "" {
			matches := s.nlp.Match(intent, "", 5)
			if len(matches) > 0 {
				sb.WriteString("Based on your intent:\n")
				for i, m := range matches {
					sb.WriteString(fmt.Sprintf("  %d. %s\n     Reason: matches '%s' (confidence: %.0f%%)\n",
						i+1, m.Command, m.Phrase, m.Similarity*100))
				}
				sb.WriteString("\n")
			}
		}

		if hostName != "" {
			suggestions, err := s.pattern.GetSuggestions(hostName, lastCmd)
			if err == nil && len(suggestions) > 0 {
				sb.WriteString(fmt.Sprintf("Based on history for %s:\n", hostName))
				for i, sug := range suggestions {
					sb.WriteString(fmt.Sprintf("  %d. %s\n     Reason: %s (confidence: %.0f%%)\n",
						i+1, sug.Command, sug.Reason, sug.Confidence*100))
				}
			}
		}

		if sb.Len() < 30 {
			sb.WriteString("Not enough history to generate suggestions yet.")
		}
		return mcp.NewToolResultText(sb.String()), nil
	})
}

// --- Tool: get_anomalies ---
func (s *Server) registerGetAnomalies(srv *server.MCPServer) {
	tool := mcp.NewTool("get_anomalies",
		mcp.WithDescription("Detect anomalies in host behavior based on historical patterns."),
		mcp.WithString("host", mcp.Required(), mcp.Description("Host name to analyze")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		hostName, err := req.RequireString("host")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		reports, err := s.pattern.DetectAnomalies(hostName)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if len(reports) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("✅ No anomalies detected for host '%s'.", hostName)), nil
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("⚠️ Anomalies detected for '%s' (%d):\n\n", hostName, len(reports)))
		for _, r := range reports {
			icon := "🟡"
			if r.Severity == "high" {
				icon = "🔴"
			} else if r.Severity == "low" {
				icon = "🟢"
			}
			sb.WriteString(fmt.Sprintf("%s [%s] %s\n   Type: %s | Time: %s\n\n",
				icon, r.Severity, r.Message, r.Type, r.Timestamp.Format("2006-01-02 15:04")))
		}
		return mcp.NewToolResultText(sb.String()), nil
	})
}

// --- Tool: learn_intent ---
func (s *Server) registerLearnIntent(srv *server.MCPServer) {
	tool := mcp.NewTool("learn_intent",
		mcp.WithDescription("Teach RAE a new intent: associate a natural language phrase with a command."),
		mcp.WithString("phrase", mcp.Required(), mcp.Description("Natural language phrase (e.g. 'update all packages')")),
		mcp.WithString("command", mcp.Required(), mcp.Description("Shell command to associate with this phrase")),
		mcp.WithString("host_os", mcp.Description("OS type this applies to (e.g. ubuntu, centos, debian)")),
	)
	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		phrase, err := req.RequireString("phrase")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		command, err := req.RequireString("command")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		hostOS := req.GetString("host_os", "")

		if err := s.store.UpsertIntent(phrase, command, hostOS); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		s.reloadIntents()

		return mcp.NewToolResultText(fmt.Sprintf(
			"✅ Learned: '%s' → '%s' (OS: %s)\nRAE will now recognize this intent in future requests.",
			phrase, command, hostOS)), nil
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
