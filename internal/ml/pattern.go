package ml

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rae/remote-agent-executor/internal/memory"
)

// PatternEngine learns command patterns and sequences
type PatternEngine struct {
	store *memory.Store
}

// NewPatternEngine creates a new pattern engine
func NewPatternEngine(store *memory.Store) *PatternEngine {
	return &PatternEngine{store: store}
}

// Suggestion represents a suggested action
type Suggestion struct {
	Command     string
	Reason      string
	Confidence  float64
	FollowsFrom string // command that usually precedes this
}

// GetSuggestions returns command suggestions based on patterns
func (p *PatternEngine) GetSuggestions(host string, lastCommand string) ([]Suggestion, error) {
	var suggestions []Suggestion

	// 1. Most frequent commands for this host
	freqs, err := p.store.GetCommandFrequency(host, 10)
	if err != nil {
		return nil, err
	}

	for i, cf := range freqs {
		if cf.Command == lastCommand {
			continue
		}
		confidence := 1.0 - float64(i)*0.08
		if confidence < 0.2 {
			confidence = 0.2
		}
		suggestions = append(suggestions, Suggestion{
			Command:    cf.Command,
			Reason:     fmt.Sprintf("Sering dijalankan di host ini (%d kali)", cf.Frequency),
			Confidence: confidence,
		})
	}

	// 2. Sequence patterns: what usually follows lastCommand
	if lastCommand != "" {
		seqSuggestions, err := p.getSequenceSuggestions(host, lastCommand)
		if err == nil {
			suggestions = append(seqSuggestions, suggestions...)
		}
	}

	// Sort by confidence
	sort.Slice(suggestions, func(i, j int) bool {
		return suggestions[i].Confidence > suggestions[j].Confidence
	})

	// Deduplicate
	seen := make(map[string]bool)
	var deduped []Suggestion
	for _, s := range suggestions {
		if !seen[s.Command] {
			seen[s.Command] = true
			deduped = append(deduped, s)
		}
	}

	if len(deduped) > 5 {
		deduped = deduped[:5]
	}
	return deduped, nil
}

// getSequenceSuggestions finds commands that usually follow a given command
func (p *PatternEngine) getSequenceSuggestions(host, prevCommand string) ([]Suggestion, error) {
	// Get recent events to find sequences
	events, err := p.store.GetEvents(host, 200)
	if err != nil {
		return nil, err
	}

	// Count what commands follow prevCommand
	followCount := make(map[string]int)
	for i := 0; i < len(events)-1; i++ {
		if events[i+1].Command == prevCommand { // events are desc, so i+1 is older
			followCount[events[i].Command]++
		}
	}

	var suggestions []Suggestion
	total := 0
	for _, count := range followCount {
		total += count
	}

	for cmd, count := range followCount {
		confidence := float64(count) / float64(total)
		if confidence > 0.15 {
			suggestions = append(suggestions, Suggestion{
				Command:     cmd,
				Reason:      fmt.Sprintf("Biasanya dijalankan setelah '%s'", truncate(prevCommand, 40)),
				Confidence:  confidence + 0.2, // boost sequence suggestions
				FollowsFrom: prevCommand,
			})
		}
	}

	return suggestions, nil
}

// AnomalyReport represents a detected anomaly
type AnomalyReport struct {
	Host      string
	Type      string
	Message   string
	Severity  string // low | medium | high
	Timestamp time.Time
}

// DetectAnomalies analyzes host events for anomalies
func (p *PatternEngine) DetectAnomalies(host string) ([]AnomalyReport, error) {
	var reports []AnomalyReport

	stats, err := p.store.GetStats(host)
	if err != nil {
		return nil, err
	}

	// 1. High failure rate
	if stats.Total > 5 {
		failRate := float64(stats.FailedCount) / float64(stats.Total)
		if failRate > 0.3 {
			severity := "medium"
			if failRate > 0.5 {
				severity = "high"
			}
			reports = append(reports, AnomalyReport{
				Host:      host,
				Type:      "high_failure_rate",
				Message:   fmt.Sprintf("Tingkat kegagalan tinggi: %.0f%% dari %d command gagal", failRate*100, stats.Total),
				Severity:  severity,
				Timestamp: time.Now(),
			})
		}
	}

	// 2. Recent consecutive failures
	recentFailed, err := p.store.GetFailedEvents(host, 5)
	if err == nil && len(recentFailed) >= 3 {
		// Check if they're consecutive (within last hour)
		if len(recentFailed) >= 3 {
			newest := recentFailed[0].Timestamp
			oldest := recentFailed[len(recentFailed)-1].Timestamp
			if newest.Sub(oldest) < time.Hour {
				reports = append(reports, AnomalyReport{
					Host:      host,
					Type:      "consecutive_failures",
					Message:   fmt.Sprintf("%d command gagal berturut-turut dalam 1 jam terakhir", len(recentFailed)),
					Severity:  "high",
					Timestamp: time.Now(),
				})
			}
		}
	}

	// 3. Unusual commands (commands not seen before in last 30 days)
	recentEvents, err := p.store.GetEventsSince(host, time.Now().Add(-24*time.Hour), 20)
	if err == nil {
		allCmds, _ := p.store.GetAllCommands(host)
		cmdSet := make(map[string]bool)
		for _, cmd := range allCmds {
			cmdSet[cmd] = true
		}

		for _, event := range recentEvents {
			// Normalize command for comparison
			baseCmd := extractBaseCommand(event.Command)
			if !cmdSet[baseCmd] && baseCmd != "" {
				reports = append(reports, AnomalyReport{
					Host:      host,
					Type:      "unusual_command",
					Message:   fmt.Sprintf("Command tidak biasa dideteksi: '%s'", truncate(event.Command, 60)),
					Severity:  "low",
					Timestamp: event.Timestamp,
				})
				break // only report once
			}
		}
	}

	return reports, nil
}

func extractBaseCommand(cmd string) string {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
