package executor

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rae/remote-agent-executor/internal/inventory"
	"github.com/rae/remote-agent-executor/internal/memory"
	"github.com/rae/remote-agent-executor/internal/output"
	"github.com/rae/remote-agent-executor/internal/playbook"
	sshclient "github.com/rae/remote-agent-executor/internal/ssh"
)

// Executor runs tasks on remote hosts
type Executor struct {
	pool      *sshclient.Pool
	store     *memory.Store
	dryRun    bool
	userInput string // original natural language input (for memory)
}

// New creates a new executor
func New(store *memory.Store, dryRun bool) *Executor {
	return &Executor{
		pool:   sshclient.NewPool(),
		store:  store,
		dryRun: dryRun,
	}
}

// SetUserInput sets the original user input for memory logging
func (e *Executor) SetUserInput(input string) {
	e.userInput = input
}

// Close cleans up resources
func (e *Executor) Close() {
	e.pool.Close()
}

// RunPlaybook executes a playbook against an inventory
func (e *Executor) RunPlaybook(pb playbook.Playbook, inv *inventory.Inventory) []output.PlayRecap {
	var allRecaps []output.PlayRecap

	for _, play := range pb {
		output.PrintPlay(play.Name, nil)

		hosts, err := inv.GetHosts(play.Hosts)
		if err != nil {
			output.PrintError("getting hosts for play '%s': %v", play.Name, err)
			continue
		}

		recaps := e.runPlay(play, hosts)
		allRecaps = append(allRecaps, recaps...)
	}

	output.PrintRecap(allRecaps)
	return allRecaps
}

func (e *Executor) runPlay(play playbook.Play, hosts []*inventory.Host) []output.PlayRecap {
	recaps := make([]output.PlayRecap, len(hosts))
	for i, h := range hosts {
		recaps[i].Host = h.Name
	}

	// Merge play vars
	vars := make(map[string]string)
	for k, v := range play.Vars {
		vars[k] = v
	}

	// Execute tasks sequentially per host, hosts in parallel
	var wg sync.WaitGroup
	for i, host := range hosts {
		wg.Add(1)
		go func(idx int, h *inventory.Host) {
			defer wg.Done()
			recap := &recaps[idx]
			for _, task := range play.Tasks {
				result := e.runTask(task, h, vars, play.Sudo || task.Sudo)
				switch result.Status {
				case output.StatusOK:
					recap.OK++
				case output.StatusChanged:
					recap.Changed++
				case output.StatusFailed:
					recap.Failed++
				case output.StatusSkipped:
					recap.Skipped++
				}
				output.PrintTaskResult(result)
				if result.Status == output.StatusFailed {
					break // stop on failure
				}
			}
		}(i, host)
	}
	wg.Wait()
	return recaps
}

func (e *Executor) runTask(task playbook.Task, host *inventory.Host, vars map[string]string, sudo bool) output.TaskResult {
	output.PrintTaskHeader(task.Name)

	result := output.TaskResult{
		Host:     host.Name,
		TaskName: task.Name,
	}

	moduleType, cmd, err := task.GetCommand(vars)
	if err != nil {
		result.Status = output.StatusFailed
		result.Error = err
		return result
	}

	if e.dryRun {
		output.PrintInfo("[DRY-RUN] Would run on %s: %s", host.Name, cmd)
		result.Status = output.StatusSkipped
		return result
	}

	if moduleType == "copy" {
		// TODO: SCP implementation
		result.Status = output.StatusSkipped
		return result
	}

	start := time.Now()
	sshResult := e.runSSH(host, cmd, sudo)
	duration := time.Since(start)

	result.Output = sshResult.Stdout
	if sshResult.Stderr != "" {
		result.Output += "\n" + sshResult.Stderr
	}

	if sshResult.Error != nil || sshResult.ExitCode != 0 {
		result.Status = output.StatusFailed
		if sshResult.Error != nil {
			result.Error = sshResult.Error
		} else {
			result.Error = fmt.Errorf("exit code %d: %s", sshResult.ExitCode, strings.TrimSpace(sshResult.Stderr))
		}
	} else {
		// Determine if changed (heuristic: output contains "changed", "installed", etc.)
		if isChanged(sshResult.Stdout) {
			result.Status = output.StatusChanged
		} else {
			result.Status = output.StatusOK
		}
	}

	// Save to memory
	if e.store != nil {
		status := string(result.Status)
		e.store.SaveEvent(&memory.Event{
			Host:      host.Name,
			Command:   cmd,
			Output:    result.Output,
			ExitCode:  sshResult.ExitCode,
			Status:    status,
			UserInput: e.userInput,
			Duration:  duration.Milliseconds(),
			Timestamp: time.Now(),
		})
	}

	return result
}

// RunCommand executes a single ad-hoc command on a host
func (e *Executor) RunCommand(host *inventory.Host, cmd string, sudo bool, userInput string) *sshclient.Result {
	start := time.Now()
	result := e.runSSH(host, cmd, sudo)
	duration := time.Since(start)

	if e.store != nil {
		status := "ok"
		if result.ExitCode != 0 || result.Error != nil {
			status = "failed"
		}
		e.store.SaveEvent(&memory.Event{
			Host:      host.Name,
			Command:   cmd,
			Output:    result.Stdout + result.Stderr,
			ExitCode:  result.ExitCode,
			Status:    status,
			UserInput: userInput,
			Duration:  duration.Milliseconds(),
			Timestamp: time.Now(),
		})
	}

	return result
}

func (e *Executor) runSSH(host *inventory.Host, cmd string, sudo bool) *sshclient.Result {
	cfg := &sshclient.Config{
		Host:           host.Address,
		Port:           host.Port,
		User:           host.User,
		Password:       host.Password,
		PrivateKeyFile: host.PrivateKeyFile,
	}

	client, err := e.pool.Get(cfg)
	if err != nil {
		return &sshclient.Result{
			Error:    fmt.Errorf("SSH connection to %s: %w", host.Name, err),
			ExitCode: -1,
		}
	}

	if sudo {
		return client.RunSudo(cmd)
	}
	return client.Run(cmd)
}

// PingHost checks if a host is reachable via SSH
func (e *Executor) PingHost(host *inventory.Host) (bool, time.Duration, error) {
	start := time.Now()
	result := e.runSSH(host, "echo pong", false)
	duration := time.Since(start)
	if result.Error != nil {
		return false, duration, result.Error
	}
	if result.ExitCode != 0 {
		return false, duration, fmt.Errorf("exit code %d", result.ExitCode)
	}
	return true, duration, nil
}

// GetOSInfo retrieves OS information from a remote host
func (e *Executor) GetOSInfo(host *inventory.Host) (map[string]string, error) {
	info := make(map[string]string)

	// uname
	r := e.runSSH(host, "uname -a", false)
	if r.Error == nil && r.ExitCode == 0 {
		info["uname"] = strings.TrimSpace(r.Stdout)
	}

	// OS release
	r = e.runSSH(host, "cat /etc/os-release 2>/dev/null || cat /etc/redhat-release 2>/dev/null || echo 'unknown'", false)
	if r.Error == nil && r.ExitCode == 0 {
		info["os_release"] = strings.TrimSpace(r.Stdout)
		// Parse key=value pairs
		for _, line := range strings.Split(r.Stdout, "\n") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.ToLower(strings.TrimSpace(parts[0]))
				val := strings.Trim(strings.TrimSpace(parts[1]), `"`)
				info[key] = val
			}
		}
	}

	// Hostname
	r = e.runSSH(host, "hostname -f 2>/dev/null || hostname", false)
	if r.Error == nil && r.ExitCode == 0 {
		info["hostname"] = strings.TrimSpace(r.Stdout)
	}

	return info, nil
}

// GetHostFacts retrieves comprehensive host facts
func (e *Executor) GetHostFacts(host *inventory.Host) (map[string]string, error) {
	facts, err := e.GetOSInfo(host)
	if err != nil {
		return nil, err
	}

	// CPU info
	r := e.runSSH(host, "nproc 2>/dev/null || grep -c processor /proc/cpuinfo", false)
	if r.Error == nil && r.ExitCode == 0 {
		facts["cpu_count"] = strings.TrimSpace(r.Stdout)
	}

	// Memory
	r = e.runSSH(host, "free -h | awk '/^Mem:/{print $2\" total, \"$3\" used, \"$4\" free\"}'", false)
	if r.Error == nil && r.ExitCode == 0 {
		facts["memory"] = strings.TrimSpace(r.Stdout)
	}

	// Disk
	r = e.runSSH(host, "df -h / | awk 'NR==2{print $2\" total, \"$3\" used, \"$4\" free, \"$5\" used%\"}'", false)
	if r.Error == nil && r.ExitCode == 0 {
		facts["disk_root"] = strings.TrimSpace(r.Stdout)
	}

	// Uptime
	r = e.runSSH(host, "uptime -p 2>/dev/null || uptime", false)
	if r.Error == nil && r.ExitCode == 0 {
		facts["uptime"] = strings.TrimSpace(r.Stdout)
	}

	return facts, nil
}

// isChanged heuristically determines if a command made changes
func isChanged(output string) bool {
	keywords := []string{
		"installed", "upgraded", "removed", "updated", "changed",
		"created", "deleted", "modified", "restarted", "started", "stopped",
	}
	lower := strings.ToLower(output)
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
