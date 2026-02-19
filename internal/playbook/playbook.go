package playbook

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Task represents a single task in a play
type Task struct {
	Name     string            `yaml:"name"`
	Shell    string            `yaml:"shell"`
	When     string            `yaml:"when"`
	Register string            `yaml:"register"`
	Sudo     bool              `yaml:"become"`
	Vars     map[string]string `yaml:"vars"`
	// Module-specific fields
	Service *ServiceTask `yaml:"service"`
	Copy    *CopyTask    `yaml:"copy"`
}

// ServiceTask represents the service module
type ServiceTask struct {
	Name  string `yaml:"name"`
	State string `yaml:"state"` // started | stopped | restarted | reloaded
}

// CopyTask represents the copy module
type CopyTask struct {
	Src  string `yaml:"src"`
	Dest string `yaml:"dest"`
	Mode string `yaml:"mode"`
}

// Play represents a single play (a set of tasks for a group of hosts)
type Play struct {
	Name  string            `yaml:"name"`
	Hosts string            `yaml:"hosts"`
	Sudo  bool              `yaml:"become"`
	Vars  map[string]string `yaml:"vars"`
	Tasks []Task            `yaml:"tasks"`
}

// Playbook is a list of plays
type Playbook []Play

// Load reads and parses a playbook YAML file
func Load(path string) (Playbook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading playbook %s: %w", path, err)
	}

	var pb Playbook
	if err := yaml.Unmarshal(data, &pb); err != nil {
		return nil, fmt.Errorf("parsing playbook: %w", err)
	}

	return pb, nil
}

// InterpolateVars replaces {{ var }} placeholders with values from vars map
func InterpolateVars(s string, vars map[string]string) string {
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{{ "+k+" }}", v)
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return s
}

// GetCommand returns the shell command for a task
func (t *Task) GetCommand(vars map[string]string) (string, string, error) {
	if t.Shell != "" {
		cmd := InterpolateVars(t.Shell, vars)
		return "shell", cmd, nil
	}
	if t.Service != nil {
		name := InterpolateVars(t.Service.Name, vars)
		state := t.Service.State
		var cmd string
		switch state {
		case "started":
			cmd = fmt.Sprintf("systemctl start %s", name)
		case "stopped":
			cmd = fmt.Sprintf("systemctl stop %s", name)
		case "restarted":
			cmd = fmt.Sprintf("systemctl restart %s", name)
		case "reloaded":
			cmd = fmt.Sprintf("systemctl reload %s", name)
		default:
			return "", "", fmt.Errorf("unknown service state: %s", state)
		}
		return "service", cmd, nil
	}
	if t.Copy != nil {
		return "copy", "", nil // handled separately by executor
	}
	return "", "", fmt.Errorf("task '%s' has no module defined", t.Name)
}
