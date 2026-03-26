package pipeline

import (
	"context"
	"fmt"
	"sync"
	"time"

	"deployer/config"
	"deployer/health"
	"deployer/logger"
	"deployer/rollback"
	sshpkg "deployer/ssh"
)

// Pipeline orchestrates the full deployment process.
type Pipeline struct {
	cfg      *config.Config
	sshMgr   *sshpkg.Manager
	log      *logger.Logger
	rbEngine *rollback.Engine
	dryRun   bool
}

// NewPipeline creates a new deployment pipeline.
func NewPipeline(cfg *config.Config, log *logger.Logger, dryRun bool) *Pipeline {
	return &Pipeline{
		cfg:      cfg,
		sshMgr:   sshpkg.NewManager(),
		log:      log,
		rbEngine: rollback.NewEngine(cfg.Rollback, log),
		dryRun:   dryRun,
	}
}

// ServerResult tracks the outcome for each server.
type ServerResult struct {
	Server  config.Server
	Success bool
	Error   error
}

// Execute runs the full deployment pipeline.
func (p *Pipeline) Execute(ctx context.Context) error {
	startTime := time.Now()
	defer p.sshMgr.Close()

	p.log.Banner()
	p.log.Info("", "Deployment: %s", p.cfg.Name)
	if p.cfg.Description != "" {
		p.log.Info("", "Description: %s", p.cfg.Description)
	}
	p.log.Info("", "Servers: %d", len(p.cfg.Servers))
	if p.dryRun {
		p.log.Warn("", "DRY-RUN MODE — no commands will be executed")
	}
	fmt.Println()

	// Phase 1: Connect to all servers (parallel)
	if !p.dryRun {
		if err := p.connectAll(ctx); err != nil {
			return err
		}
	}

	// Phase 2: Pre-deploy steps (parallel per server)
	if len(p.cfg.PreDeploy) > 0 {
		p.log.Header("📦 PRE-DEPLOY")
		if err := p.runPhase(ctx, p.cfg.PreDeploy, "pre-deploy"); err != nil {
			p.log.Error("", "Pre-deploy failed: %v", err)
			p.triggerRollback(ctx)
			return fmt.Errorf("pre-deploy failed: %w", err)
		}
	}

	// Phase 3: Deploy steps (parallel per server)
	p.log.Header("🚀 DEPLOY")
	if err := p.runPhase(ctx, p.cfg.Deploy, "deploy"); err != nil {
		p.log.Error("", "Deployment failed: %v", err)
		p.triggerRollback(ctx)
		return fmt.Errorf("deployment failed: %w", err)
	}

	// Phase 4: Health checks
	if p.cfg.HealthCheck.Enabled && !p.dryRun {
		p.log.Header("💓 HEALTH CHECKS")
		results, err := health.RunChecks(ctx, p.cfg.HealthCheck)
		if err != nil {
			p.log.Error("", "Health checks failed: %v", err)
			for _, r := range results {
				if r.Passed {
					p.log.Success("", "  ✓ %s: %s", r.Name, r.Message)
				} else {
					p.log.Error("", "  ✗ %s: %s", r.Name, r.Message)
				}
			}
			p.triggerRollback(ctx)
			return fmt.Errorf("health checks failed: %w", err)
		}
		for _, r := range results {
			p.log.Success("", "%s: %s", r.Name, r.Message)
		}
	} else if p.cfg.HealthCheck.Enabled && p.dryRun {
		p.log.Header("💓 HEALTH CHECKS")
		for _, check := range p.cfg.HealthCheck.Checks {
			p.log.DryRun("", check.Name, fmt.Sprintf("%s → %s", check.Type, check.Endpoint))
		}
	}

	// Phase 5: Post-deploy steps (parallel per server)
	if len(p.cfg.PostDeploy) > 0 {
		p.log.Header("✨ POST-DEPLOY")
		if err := p.runPhase(ctx, p.cfg.PostDeploy, "post-deploy"); err != nil {
			p.log.Warn("", "Post-deploy had errors: %v (not triggering rollback)", err)
		}
	}

	duration := time.Since(startTime)
	p.log.Summary(len(p.cfg.Servers), 0, duration)
	p.log.Success("", "Deployment '%s' completed successfully! 🎉", p.cfg.Name)

	return nil
}

// connectAll connects to all servers concurrently.
func (p *Pipeline) connectAll(ctx context.Context) error {
	p.log.Header("🔌 CONNECTING TO SERVERS")

	var wg sync.WaitGroup
	errChan := make(chan error, len(p.cfg.Servers))

	for _, server := range p.cfg.Servers {
		wg.Add(1)
		go func(srv config.Server) {
			defer wg.Done()
			srvName := srv.Name
			if srvName == "" {
				srvName = srv.Host
			}
			p.log.Info(srvName, "Connecting to %s:%d...", srv.Host, srv.GetPort())
			_, err := p.sshMgr.Connect(srv)
			if err != nil {
				p.log.Error(srvName, "Connection failed: %v", err)
				errChan <- fmt.Errorf("failed to connect to %s: %w", srvName, err)
				return
			}
			p.log.Success(srvName, "Connected successfully")
		}(server)
	}

	wg.Wait()
	close(errChan)

	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return fmt.Errorf("failed to connect to %d server(s): %v", len(errs), errs)
	}

	return nil
}

// runPhase runs a set of deploy steps across all servers concurrently.
func (p *Pipeline) runPhase(ctx context.Context, steps []config.DeployStep, phaseName string) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(p.cfg.Servers))

	for _, server := range p.cfg.Servers {
		wg.Add(1)
		go func(srv config.Server) {
			defer wg.Done()
			if err := p.runStepsOnServer(ctx, srv, steps, phaseName); err != nil {
				errChan <- err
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
		return fmt.Errorf("%d server(s) failed during %s: %v", len(errs), phaseName, errs)
	}

	return nil
}

// runStepsOnServer runs deploy steps sequentially on a single server.
func (p *Pipeline) runStepsOnServer(ctx context.Context, server config.Server, steps []config.DeployStep, phaseName string) error {
	serverName := server.Name
	if serverName == "" {
		serverName = server.Host
	}

	for i, step := range steps {
		stepName := step.Name
		if stepName == "" {
			stepName = fmt.Sprintf("%s step %d", phaseName, i+1)
		}

		// Check if this step should run on this server (tag filtering)
		if !shouldRunOnServer(step, server) {
			p.log.Info(serverName, "Skipping '%s' (tag mismatch)", stepName)
			continue
		}

		if p.dryRun {
			p.log.DryRun(serverName, stepName, step.Command)
			continue
		}

		p.log.Step(serverName, stepName)
		p.log.Command(serverName, step.Command)

		client, ok := p.sshMgr.GetClient(server)
		if !ok {
			return fmt.Errorf("no SSH connection for %s", serverName)
		}

		timeout := step.GetTimeout()
		cmdCtx, cancel := context.WithTimeout(ctx, timeout)
		stdout, stderr, err := p.sshMgr.RunCommand(cmdCtx, client, step.Command)
		cancel()

		if stdout != "" {
			p.log.Output(serverName, stdout)
		}
		if stderr != "" {
			p.log.Output(serverName, stderr)
		}

		if err != nil {
			p.log.Error(serverName, "Step '%s' failed: %v", stepName, err)
			if step.ContinueOn != "always" {
				return fmt.Errorf("step '%s' failed on %s: %w", stepName, serverName, err)
			}
			p.log.Warn(serverName, "Continuing despite error (continue_on: always)")
		} else {
			p.log.Success(serverName, "Step '%s' completed", stepName)
			p.rbEngine.RecordStep(server, step)
		}
	}

	return nil
}

// shouldRunOnServer checks if a step should run on a server based on tags.
func shouldRunOnServer(step config.DeployStep, server config.Server) bool {
	if len(step.Tags) == 0 {
		return true // no tag filter — runs on all servers
	}
	for _, stepTag := range step.Tags {
		for _, serverTag := range server.Tags {
			if stepTag == serverTag {
				return true
			}
		}
	}
	return false
}

// triggerRollback runs the rollback procedure.
func (p *Pipeline) triggerRollback(ctx context.Context) {
	p.log.Error("", "Initiating rollback due to failure...")
	if err := p.rbEngine.Rollback(ctx, p.sshMgr, p.dryRun); err != nil {
		p.log.Error("", "Rollback encountered errors: %v", err)
	}
}
