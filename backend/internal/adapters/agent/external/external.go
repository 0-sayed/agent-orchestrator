// Package external implements the configurable external worker harness.
package external

import (
	"context"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters"
	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/agentbase"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const adapterID = "external"

// Plugin launches a project-configured argv as an AO worker.
type Plugin struct {
	agentbase.Base
}

// New returns a ready-to-register external worker adapter.
func New() *Plugin {
	return &Plugin{}
}

var _ adapters.Adapter = (*Plugin)(nil)
var _ ports.Agent = (*Plugin)(nil)

// Manifest returns the adapter's static self-description.
func (p *Plugin) Manifest() adapters.Manifest {
	return adapters.Manifest{
		ID:          adapterID,
		Name:        "External",
		Description: "Run a project-configured external worker command.",
		Version:     "0.0.1",
		Capabilities: []adapters.Capability{
			adapters.CapabilityAgent,
		},
	}
}

// GetConfigSpec exposes the argv required by this adapter.
func (p *Plugin) GetConfigSpec(ctx context.Context) (ports.ConfigSpec, error) {
	if err := ctx.Err(); err != nil {
		return ports.ConfigSpec{}, err
	}
	return ports.ConfigSpec{Fields: []ports.ConfigField{{
		Key:         "command",
		Type:        ports.ConfigFieldStringList,
		Description: "Command argv prefix for the external worker.",
		Required:    true,
	}}}, nil
}

// GetPromptDeliveryStrategy reports that the prompt is included in the argv.
func (p *Plugin) GetPromptDeliveryStrategy(ctx context.Context, _ ports.LaunchConfig) (ports.PromptDeliveryStrategy, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return ports.PromptDeliveryInCommand, nil
}

// GetLaunchCommand appends the fresh-launch operation and literal prompt argv.
func (p *Plugin) GetLaunchCommand(ctx context.Context, cfg ports.LaunchConfig) ([]string, error) {
	cmd, err := command(ctx, cfg.Config, "start")
	if err != nil {
		return nil, err
	}
	return append(cmd, "--prompt", cfg.Prompt), nil
}

// GetRestoreCommand appends the restore operation to the configured argv.
func (p *Plugin) GetRestoreCommand(ctx context.Context, cfg ports.RestoreConfig) ([]string, bool, error) {
	cmd, err := command(ctx, cfg.Config, "restore")
	if err != nil {
		return nil, false, err
	}
	return cmd, true, nil
}

func command(ctx context.Context, cfg domain.AgentConfig, operation string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(cfg.Command) == 0 {
		return nil, fmt.Errorf("external: command argv is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("external: invalid agent config: %w", err)
	}
	cmd := make([]string, 0, len(cfg.Command)+1)
	cmd = append(cmd, cfg.Command...)
	return append(cmd, operation), nil
}

// DeriveActivityState maps lifecycle events emitted by an external worker
// wrapper onto AO's durable activity model.
func DeriveActivityState(event string, _ []byte) (domain.ActivityState, bool) {
	switch event {
	case "session-start":
		return domain.ActivityActive, true
	case "session-end":
		return domain.ActivityExited, true
	default:
		return "", false
	}
}
