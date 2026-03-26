package ssh

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"deployer/config"

	"golang.org/x/crypto/ssh"
)

// Manager handles SSH connections to multiple servers.
type Manager struct {
	mu      sync.Mutex
	clients map[string]*ssh.Client
}

// NewManager creates a new SSH Manager.
func NewManager() *Manager {
	return &Manager{
		clients: make(map[string]*ssh.Client),
	}
}

// Connect establishes an SSH connection to the specified server.
func (m *Manager) Connect(server config.Server) (*ssh.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Return existing connection if available
	key := fmt.Sprintf("%s:%d", server.Host, server.GetPort())
	if client, ok := m.clients[key]; ok {
		return client, nil
	}

	authMethods := []ssh.AuthMethod{}

	// Key-based auth
	if server.KeyPath != "" {
		keyData, err := os.ReadFile(server.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read SSH key %s: %w", server.KeyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(keyData)
		if err != nil {
			return nil, fmt.Errorf("failed to parse SSH key %s: %w", server.KeyPath, err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	// Password auth
	if server.Password != "" {
		authMethods = append(authMethods, ssh.Password(server.Password))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no authentication method provided for %s", server.Host)
	}

	cfg := &ssh.ClientConfig{
		User:            server.User,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // In production, use known_hosts
		Timeout:         30 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", server.Host, server.GetPort())
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	m.clients[key] = client
	return client, nil
}

// RunCommand executes a command on the given SSH client with a timeout context.
func (m *Manager) RunCommand(ctx context.Context, client *ssh.Client, command string) (string, string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", "", fmt.Errorf("failed to create SSH session: %w", err)
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	// Run command with context timeout
	done := make(chan error, 1)
	go func() {
		done <- session.Run(command)
	}()

	select {
	case <-ctx.Done():
		// Attempt to kill the session
		_ = session.Signal(ssh.SIGTERM)
		return stdout.String(), stderr.String(), fmt.Errorf("command timed out: %w", ctx.Err())
	case err := <-done:
		return stdout.String(), stderr.String(), err
	}
}

// GetClient returns an existing SSH client for a server.
func (m *Manager) GetClient(server config.Server) (*ssh.Client, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%s:%d", server.Host, server.GetPort())
	client, ok := m.clients[key]
	return client, ok
}

// Close closes all SSH connections.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, client := range m.clients {
		client.Close()
		delete(m.clients, key)
	}
}
