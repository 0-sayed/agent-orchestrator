package external

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestGetLaunchCommandAppendsStartWithoutShellEvaluation(t *testing.T) {
	p := New()
	command := []string{"node", "worker.js", "argument with spaces", "; echo unsafe"}
	prompt := "Fix $(touch /tmp/unsafe) and preserve 'quotes'\nsecond line"

	got, err := p.GetLaunchCommand(context.Background(), ports.LaunchConfig{
		Config: domain.AgentConfig{Command: command},
		Prompt: prompt,
	})
	if err != nil {
		t.Fatalf("GetLaunchCommand: %v", err)
	}
	want := []string{"node", "worker.js", "argument with spaces", "; echo unsafe", "start", "--prompt", prompt}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("command = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(command, []string{"node", "worker.js", "argument with spaces", "; echo unsafe"}) {
		t.Fatalf("configured command was mutated: %#v", command)
	}
}

func TestGetPromptDeliveryStrategyIsInCommand(t *testing.T) {
	p := New()
	got, err := p.GetPromptDeliveryStrategy(context.Background(), ports.LaunchConfig{})
	if err != nil {
		t.Fatalf("GetPromptDeliveryStrategy: %v", err)
	}
	if got != ports.PromptDeliveryInCommand {
		t.Fatalf("strategy = %q, want %q", got, ports.PromptDeliveryInCommand)
	}
}

func TestGetRestoreCommandAppendsRestore(t *testing.T) {
	p := New()
	got, ok, err := p.GetRestoreCommand(context.Background(), ports.RestoreConfig{
		Config: domain.AgentConfig{Command: []string{"/opt/worker", "--mode", "external"}},
	})
	if err != nil {
		t.Fatalf("GetRestoreCommand: %v", err)
	}
	if !ok {
		t.Fatal("GetRestoreCommand ok = false, want true")
	}
	want := []string{"/opt/worker", "--mode", "external", "restore"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("command = %#v, want %#v", got, want)
	}
}

func TestCommandsRejectMissingCommand(t *testing.T) {
	p := New()
	if _, err := p.GetLaunchCommand(context.Background(), ports.LaunchConfig{}); err == nil || !strings.Contains(err.Error(), "command") {
		t.Fatalf("GetLaunchCommand error = %v, want command validation error", err)
	}
	if _, ok, err := p.GetRestoreCommand(context.Background(), ports.RestoreConfig{}); err == nil || ok || !strings.Contains(err.Error(), "command") {
		t.Fatalf("GetRestoreCommand = ok %v, err %v; want command validation error", ok, err)
	}
}

func TestCommandsRejectWhitespaceOnlyArgvElement(t *testing.T) {
	p := New()
	cfg := domain.AgentConfig{Command: []string{"worker", " \t"}}
	if _, err := p.GetLaunchCommand(context.Background(), ports.LaunchConfig{Config: cfg}); err == nil || !strings.Contains(err.Error(), "command[1]") {
		t.Fatalf("GetLaunchCommand error = %v, want command[1] validation error", err)
	}
	if _, ok, err := p.GetRestoreCommand(context.Background(), ports.RestoreConfig{Config: cfg}); err == nil || ok || !strings.Contains(err.Error(), "command[1]") {
		t.Fatalf("GetRestoreCommand = ok %v, err %v; want command[1] validation error", ok, err)
	}
}

func TestCommandsHonorContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := New()
	cfg := domain.AgentConfig{Command: []string{"worker"}}

	if _, err := p.GetLaunchCommand(ctx, ports.LaunchConfig{Config: cfg}); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetLaunchCommand error = %v, want context canceled", err)
	}
	if _, ok, err := p.GetRestoreCommand(ctx, ports.RestoreConfig{Config: cfg}); !errors.Is(err, context.Canceled) || ok {
		t.Fatalf("GetRestoreCommand = ok %v, err %v; want context canceled", ok, err)
	}
}

func TestProjectSpecificCommandIsNotGloballyProbed(t *testing.T) {
	p := New()
	if _, ok := any(p).(ports.AgentBinaryResolver); ok {
		t.Fatal("external adapter implements AgentBinaryResolver; command readiness is project-specific")
	}
	if _, ok := any(p).(ports.AgentAuthChecker); ok {
		t.Fatal("external adapter implements AgentAuthChecker; command auth is project-specific")
	}
}

func TestDeriveActivityStateMapsExternalWorkerLifecycle(t *testing.T) {
	tests := []struct {
		event string
		want  domain.ActivityState
		ok    bool
	}{
		{event: "session-start", want: domain.ActivityActive, ok: true},
		{event: "session-end", want: domain.ActivityExited, ok: true},
		{event: "unknown", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.event, func(t *testing.T) {
			got, ok := DeriveActivityState(tt.event, nil)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("DeriveActivityState(%q) = (%q, %v), want (%q, %v)", tt.event, got, ok, tt.want, tt.ok)
			}
		})
	}
}
