package output

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
)

var (
	colorOK      = color.New(color.FgGreen, color.Bold)
	colorChanged = color.New(color.FgYellow, color.Bold)
	colorFailed  = color.New(color.FgRed, color.Bold)
	colorSkipped = color.New(color.FgCyan, color.Bold)
	colorHost    = color.New(color.FgMagenta, color.Bold)
	colorTask    = color.New(color.FgWhite, color.Bold)
	colorInfo    = color.New(color.FgBlue)
	colorWarn    = color.New(color.FgYellow)
	colorAnomaly = color.New(color.FgRed, color.BgYellow, color.Bold)
)

// Status represents the result of a task execution
type Status string

const (
	StatusOK      Status = "ok"
	StatusChanged Status = "changed"
	StatusFailed  Status = "failed"
	StatusSkipped Status = "skipped"
)

// TaskResult holds the result of a single task on a host
type TaskResult struct {
	Host     string
	TaskName string
	Status   Status
	Output   string
	Error    error
	Duration time.Duration
}

// PlayRecap holds summary stats per host
type PlayRecap struct {
	Host    string
	OK      int
	Changed int
	Failed  int
	Skipped int
}

// PrintBanner prints the RAE banner
func PrintBanner() {
	color.New(color.FgCyan, color.Bold).Println(`
 ██████╗  █████╗ ███████╗
 ██╔══██╗██╔══██╗██╔════╝
 ██████╔╝███████║█████╗  
 ██╔══██╗██╔══██║██╔══╝  
 ██║  ██║██║  ██║███████╗
 ╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
 Remote Agent Executor v0.1.0`)
	fmt.Println()
}

// PrintPlay prints the play header
func PrintPlay(name string, hosts []string) {
	fmt.Println()
	colorTask.Printf("PLAY [%s] ", name)
	fmt.Println(strings.Repeat("*", max(0, 60-len(name)-8)))
}

// PrintTaskHeader prints a task header
func PrintTaskHeader(name string) {
	fmt.Println()
	colorTask.Printf("TASK [%s] ", name)
	fmt.Println(strings.Repeat("*", max(0, 60-len(name)-7)))
}

// PrintTaskResult prints the result of a task on a host
func PrintTaskResult(r TaskResult) {
	prefix := colorHost.Sprintf("[%s]", r.Host)
	switch r.Status {
	case StatusOK:
		colorOK.Printf("ok: ")
		fmt.Printf("%s\n", prefix)
	case StatusChanged:
		colorChanged.Printf("changed: ")
		fmt.Printf("%s\n", prefix)
	case StatusFailed:
		colorFailed.Printf("FAILED: ")
		fmt.Printf("%s\n", prefix)
		if r.Error != nil {
			colorFailed.Printf("  => %s\n", r.Error.Error())
		}
	case StatusSkipped:
		colorSkipped.Printf("skipping: ")
		fmt.Printf("%s\n", prefix)
	}
	if r.Output != "" && r.Status != StatusOK {
		lines := strings.Split(strings.TrimSpace(r.Output), "\n")
		for _, line := range lines {
			fmt.Printf("  %s\n", line)
		}
	}
}

// PrintCommandOutput prints raw command output with host prefix
func PrintCommandOutput(host, output string, status Status) {
	prefix := colorHost.Sprintf("[%s]", host)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		switch status {
		case StatusFailed:
			colorFailed.Printf("%s ", prefix)
		default:
			colorOK.Printf("%s ", prefix)
		}
		fmt.Println(line)
	}
}

// PrintRecap prints the play recap summary
func PrintRecap(recaps []PlayRecap) {
	fmt.Println()
	colorTask.Print("PLAY RECAP ")
	fmt.Println(strings.Repeat("*", 50))
	for _, r := range recaps {
		colorHost.Printf("%-20s", r.Host)
		fmt.Printf(": ")
		colorOK.Printf("ok=%-4d", r.OK)
		colorChanged.Printf("changed=%-4d", r.Changed)
		colorFailed.Printf("failed=%-4d", r.Failed)
		colorSkipped.Printf("skipped=%-4d", r.Skipped)
		fmt.Println()
	}
}

// PrintInfo prints an informational message
func PrintInfo(format string, args ...interface{}) {
	colorInfo.Printf("[INFO] "+format+"\n", args...)
}

// PrintWarn prints a warning message
func PrintWarn(format string, args ...interface{}) {
	colorWarn.Printf("[WARN] "+format+"\n", args...)
}

// PrintError prints an error message
func PrintError(format string, args ...interface{}) {
	colorFailed.Printf("[ERROR] "+format+"\n", args...)
}

// PrintAnomaly prints an anomaly alert
func PrintAnomaly(host, message string) {
	colorAnomaly.Printf("⚠ ANOMALY [%s]: %s\n", host, message)
}

// PrintSuggestion prints an ML-based suggestion
func PrintSuggestion(suggestion string) {
	color.New(color.FgCyan).Printf("💡 Suggestion: %s\n", suggestion)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
