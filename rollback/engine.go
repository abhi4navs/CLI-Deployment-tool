package rollback

import (
	"context"
	"fmt"
	"sync"

	"deployer/config"
	"deployer/logger"
	sshpkg "deployer/ssh"
)

// CompletedStep tracks a step that was executed on a specific server.
type CompletedStep struct {
	Server config.Server
	Step   config.DeployStep
}

// Engine manages rollback state and execution.
type Engine struct {
	mu             sync.Mutex
	completedSteps []CompletedStep
	rollbackSteps  []config.DeployStep
	log            *logger.Logger
}

// NewEngine creates a new rollback engine.
func NewEngine(rollbackSteps []config.DeployStep, log *logger.Logger) *Engine {
	return &Engine{
		rollbackSteps: rollbackSteps,
		log:           log,
	}
}

// RecordStep records a deployment step as completed on a server.
func (e *Engine) RecordStep(server config.Server, step config.DeployStep) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.completedSteps = append(e.completedSteps, CompletedStep{
		Server: server,
		Step:   step,
	})
}

// GetAffectedServers returns the unique list of servers that had steps executed.
func (e *Engine) GetAffectedServers() []config.Server {
	e.mu.Lock()
	defer e.mu.Unlock()

	seen := make(map[string]bool)
	var servers []config.Server
	for _, cs := range e.completedSteps {
		key := fmt.Sprintf("%s:%d", cs.Server.Host, cs.Server.GetPort())
		if !seen[key] {
			seen[key] = true
			servers = append(servers, cs.Server)
		}
	}
	return servers
}

// Rollback executes rollback commands on all affected servers concurrently.
func (e *Engine) Rollback(ctx context.Context, sshMgr *sshpkg.Manager, dryRun bool) error {
	if len(e.rollbackSteps) == 0 {
		e.log.Warn("", "No rollback steps configured — skipping rollback")
		return nil
	}

	servers := e.GetAffectedServers()
	if len(servers) == 0 {
		e.log.Warn("", "No servers affected — nothing to rollback")
		return nil
	}

	e.log.Header("⏪ ROLLBACK IN PROGRESS")

	var wg sync.WaitGroup
	errChan := make(chan error, len(servers))

	for _, server := range servers {
		wg.Add(1)
		go func(srv config.Server) {
			defer wg.Done()
			if err := e.rollbackServer(ctx, sshMgr, srv, dryRun); err != nil {
				errChan <- fmt.Errorf("rollback failed on %s: %w", srv.Name, err)
			}
		}(server)
	}

	wg.Wait()
	close(errChan)

	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		e.log.Error("", "Rollback completed with %d error(s)", len(errs))
		return fmt.Errorf("rollback had %d error(s): %v", len(errs), errs)
	}

	e.log.Success("", "Rollback completed successfully on all affected servers")
	return nil
}

// rollbackServer executes the rollback steps on a single server in reverse order.
func (e *Engine) rollbackServer(ctx context.Context, sshMgr *sshpkg.Manager, server config.Server, dryRun bool) error {
	serverName := server.Name
	if serverName == "" {
		serverName = server.Host
	}

	// Execute rollback steps in reverse order
	for i := len(e.rollbackSteps) - 1; i >= 0; i-- {
		step := e.rollbackSteps[i]
		stepName := step.Name
		if stepName == "" {
			stepName = fmt.Sprintf("Rollback step %d", len(e.rollbackSteps)-i)
		}

		if dryRun {
			e.log.DryRun(serverName, stepName, step.Command)
			continue
		}

		e.log.Step(serverName, fmt.Sprintf("Rollback: %s", stepName))
		e.log.Command(serverName, step.Command)

		client, ok := sshMgr.GetClient(server)
		if !ok {
			e.log.Error(serverName, "No SSH connection available for rollback")
			continue
		}

		timeout := step.GetTimeout()
		cmdCtx, cancel := context.WithTimeout(ctx, timeout)
		stdout, stderr, err := sshMgr.RunCommand(cmdCtx, client, step.Command)
		cancel()

		if stdout != "" {
			e.log.Output(serverName, stdout)
		}
		if stderr != "" {
			e.log.Output(serverName, stderr)
		}

		if err != nil {
			e.log.Error(serverName, "Rollback step '%s' failed: %v", stepName, err)
			// Continue with remaining rollback steps even if one fails
			continue
		}

		e.log.Success(serverName, "Rollback step '%s' completed", stepName)
	}

	return nil
}
