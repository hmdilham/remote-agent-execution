package ssh

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Config holds SSH connection parameters
type Config struct {
	Host           string
	Port           int
	User           string
	Password       string
	PrivateKeyFile string
	Timeout        time.Duration
}

// Result holds the output of a remote command
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
	Error    error
}

// Client is a persistent SSH connection to a host
type Client struct {
	config *Config
	client *ssh.Client
	mu     sync.Mutex
}

// Pool manages SSH connections per host
type Pool struct {
	clients map[string]*Client
	mu      sync.RWMutex
}

// NewPool creates a new connection pool
func NewPool() *Pool {
	return &Pool{
		clients: make(map[string]*Client),
	}
}

// Get returns a connected SSH client for the given config, reusing existing connections
func (p *Pool) Get(cfg *Config) (*Client, error) {
	key := fmt.Sprintf("%s@%s:%d", cfg.User, cfg.Host, cfg.Port)

	p.mu.RLock()
	if c, ok := p.clients[key]; ok {
		p.mu.RUnlock()
		// Check if connection is still alive
		if c.isAlive() {
			return c, nil
		}
	} else {
		p.mu.RUnlock()
	}

	// Create new connection
	c, err := newClient(cfg)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	p.clients[key] = c
	p.mu.Unlock()

	return c, nil
}

// Close closes all connections in the pool
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.clients {
		c.Close()
	}
}

func newClient(cfg *Config) (*Client, error) {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	authMethods, err := buildAuthMethods(cfg)
	if err != nil {
		return nil, err
	}

	sshCfg := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // TODO: known_hosts support
		Timeout:         timeout,
	}

	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", addr, err)
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, sshCfg)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SSH handshake to %s: %w", addr, err)
	}

	return &Client{
		config: cfg,
		client: ssh.NewClient(sshConn, chans, reqs),
	}, nil
}

func buildAuthMethods(cfg *Config) ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod

	// Key-based auth
	if cfg.PrivateKeyFile != "" {
		key, err := os.ReadFile(cfg.PrivateKeyFile)
		if err != nil {
			return nil, fmt.Errorf("reading private key %s: %w", cfg.PrivateKeyFile, err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("parsing private key: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}

	// Password auth
	if cfg.Password != "" {
		methods = append(methods, ssh.Password(cfg.Password))
	}

	// Try default SSH agent / default keys if nothing specified
	if len(methods) == 0 {
		home, _ := os.UserHomeDir()
		for _, keyName := range []string{"id_rsa", "id_ed25519", "id_ecdsa"} {
			keyPath := fmt.Sprintf("%s/.ssh/%s", home, keyName)
			if data, err := os.ReadFile(keyPath); err == nil {
				if signer, err := ssh.ParsePrivateKey(data); err == nil {
					methods = append(methods, ssh.PublicKeys(signer))
					break
				}
			}
		}
	}

	if len(methods) == 0 {
		return nil, fmt.Errorf("no authentication method available for %s", cfg.Host)
	}

	return methods, nil
}

// Run executes a command on the remote host
func (c *Client) Run(command string) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()

	start := time.Now()
	result := &Result{}

	session, err := c.client.NewSession()
	if err != nil {
		result.Error = fmt.Errorf("creating SSH session: %w", err)
		result.ExitCode = -1
		return result
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	err = session.Run(command)
	result.Duration = time.Since(start)
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	if err != nil {
		if exitErr, ok := err.(*ssh.ExitError); ok {
			result.ExitCode = exitErr.ExitStatus()
		} else {
			result.ExitCode = -1
			result.Error = err
		}
	}

	return result
}

// RunSudo runs a command with sudo
func (c *Client) RunSudo(command string) *Result {
	return c.Run("sudo " + command)
}

// Close closes the SSH connection
func (c *Client) Close() {
	if c.client != nil {
		c.client.Close()
	}
}

func (c *Client) isAlive() bool {
	if c.client == nil {
		return false
	}
	_, _, err := c.client.SendRequest("keepalive@openssh.com", true, nil)
	return err == nil
}
