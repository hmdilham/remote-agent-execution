package inventory

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Host represents a single remote machine
type Host struct {
	Name           string            `yaml:"-"`
	Address        string            `yaml:"ansible_host"`
	User           string            `yaml:"ansible_user"`
	Port           int               `yaml:"ansible_port"`
	Password       string            `yaml:"ansible_password"`
	PrivateKeyFile string            `yaml:"ansible_ssh_private_key_file"`
	Vars           map[string]string `yaml:",inline"`
}

// Group represents a group of hosts
type Group struct {
	Hosts []string          `yaml:"hosts"`
	Vars  map[string]string `yaml:"vars"`
}

// inventoryFile is the raw YAML structure
type inventoryFile struct {
	All struct {
		Hosts  map[string]*Host  `yaml:"hosts"`
		Groups map[string]*Group `yaml:"groups"`
		Vars   map[string]string `yaml:"vars"`
	} `yaml:"all"`
}

// Inventory holds all hosts and groups
type Inventory struct {
	Hosts  map[string]*Host
	Groups map[string]*Group
}

// Load reads and parses an inventory YAML file
func Load(path string) (*Inventory, error) {
	// Expand ~ in path
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err == nil {
			path = filepath.Join(home, path[1:])
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading inventory %s: %w", path, err)
	}

	var raw inventoryFile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing inventory: %w", err)
	}

	inv := &Inventory{
		Hosts:  make(map[string]*Host),
		Groups: make(map[string]*Group),
	}

	// Process hosts
	for name, host := range raw.All.Hosts {
		if host == nil {
			host = &Host{}
		}
		host.Name = name
		// Default values
		if host.Port == 0 {
			host.Port = 22
		}
		if host.User == "" {
			host.User = "root"
		}
		if host.Address == "" {
			host.Address = name
		}
		// Expand ~ in key file
		if host.PrivateKeyFile != "" && host.PrivateKeyFile[0] == '~' {
			home, _ := os.UserHomeDir()
			host.PrivateKeyFile = filepath.Join(home, host.PrivateKeyFile[1:])
		}
		// Apply global vars
		if host.Vars == nil {
			host.Vars = make(map[string]string)
		}
		for k, v := range raw.All.Vars {
			if _, exists := host.Vars[k]; !exists {
				host.Vars[k] = v
			}
		}
		inv.Hosts[name] = host
	}

	// Process groups
	for name, group := range raw.All.Groups {
		if group == nil {
			group = &Group{}
		}
		inv.Groups[name] = group
	}

	return inv, nil
}

// GetHosts returns hosts matching a pattern ("all", group name, or host name)
func (inv *Inventory) GetHosts(pattern string) ([]*Host, error) {
	if pattern == "all" || pattern == "" {
		hosts := make([]*Host, 0, len(inv.Hosts))
		for _, h := range inv.Hosts {
			hosts = append(hosts, h)
		}
		return hosts, nil
	}

	// Check if it's a group
	if group, ok := inv.Groups[pattern]; ok {
		var hosts []*Host
		for _, name := range group.Hosts {
			if h, ok := inv.Hosts[name]; ok {
				hosts = append(hosts, h)
			}
		}
		return hosts, nil
	}

	// Check if it's a single host
	if h, ok := inv.Hosts[pattern]; ok {
		return []*Host{h}, nil
	}

	return nil, fmt.Errorf("no hosts found for pattern: %s", pattern)
}

// ListHostNames returns all host names
func (inv *Inventory) ListHostNames() []string {
	names := make([]string, 0, len(inv.Hosts))
	for name := range inv.Hosts {
		names = append(names, name)
	}
	return names
}

// ListGroups returns all group names
func (inv *Inventory) ListGroups() []string {
	groups := make([]string, 0, len(inv.Groups))
	for name := range inv.Groups {
		groups = append(groups, name)
	}
	return groups
}
