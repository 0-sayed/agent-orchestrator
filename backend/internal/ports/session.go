package ports

import (
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// ErrSessionNotFound reports an observation for an unknown session id.
var (
	ErrSessionNotFound             = errors.New("session not found")
	ErrSessionIDAlreadyExists      = errors.New("session id already exists")
	ErrExplicitSessionIDWorkerOnly = errors.New("explicit session id is only supported for worker sessions")
)

// SpawnConfig is the request to start a new session: which project/issue, which
// agent harness, and the branch/prompt the agent launches with.
type SpawnConfig struct {
	ProjectID domain.ProjectID
	// SessionID optionally requests a specific worker identity. Empty preserves
	// the store-generated "{project}-{num}" behavior.
	SessionID domain.SessionID
	IssueID   domain.IssueID
	// IssueContext is optional pre-fetched tracker context for the task prompt.
	// Standing rules stay in SystemPrompt; issue facts belong to the user task.
	IssueContext string
	Kind         domain.SessionKind
	Harness      domain.AgentHarness
	Branch       string
	Prompt       string

	// DisplayName is the user-facing sidebar label. Empty falls back to the
	// session id in the read model (e.g. orchestrator sessions).
	DisplayName string
}
