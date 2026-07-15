package domain

import (
	"strings"
	"testing"
)

func TestAgentConfigValidateCommand(t *testing.T) {
	tests := []struct {
		name    string
		command []string
		wantErr string
	}{
		{name: "unset"},
		{name: "argv", command: []string{"node", "worker.js", "--config", "path with spaces.json"}},
		{name: "empty", command: []string{}, wantErr: "must not be empty"},
		{name: "empty element", command: []string{"node", ""}, wantErr: "command[1]"},
		{name: "whitespace element", command: []string{"node", " \t"}, wantErr: "command[1]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := (AgentConfig{Command: tt.command}).Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
