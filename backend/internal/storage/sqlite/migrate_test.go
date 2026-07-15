package sqlite

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// TestMigrateAllowsEveryShippedHarness guards against the collapsed-migration
// silent-no-op concern: a hand-written replace() that fails to widen the
// sessions.harness CHECK (because the target substring drifted) leaves the
// schema accepting only the original harnesses while migrate() still reports
// success. This test opens a fresh DB, runs the migrations, and asserts the
// live sessions schema admits every harness the domain ships, building the
// expected set from the domain constants so it can't silently drift.
func TestMigrateAllowsEveryShippedHarness(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "ao.db")+pragmas)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var schema string
	if err := db.QueryRow(
		"SELECT sql FROM sqlite_master WHERE type='table' AND name='sessions'",
	).Scan(&schema); err != nil {
		t.Fatalf("read sessions schema: %v", err)
	}

	harnesses := []domain.AgentHarness{
		domain.HarnessClaudeCode,
		domain.HarnessCodex,
		domain.HarnessAider,
		domain.HarnessOpenCode,
		domain.HarnessGrok,
		domain.HarnessDroid,
		domain.HarnessAmp,
		domain.HarnessAgy,
		domain.HarnessCrush,
		domain.HarnessCursor,
		domain.HarnessQwen,
		domain.HarnessCopilot,
		domain.HarnessGoose,
		domain.HarnessAuggie,
		domain.HarnessContinue,
		domain.HarnessDevin,
		domain.HarnessCline,
		domain.HarnessKimi,
		domain.HarnessKiro,
		domain.HarnessKilocode,
		domain.HarnessVibe,
		domain.HarnessPi,
		domain.HarnessAutohand,
		domain.HarnessExternal,
	}

	for _, h := range harnesses {
		if !strings.Contains(schema, "'"+string(h)+"'") {
			t.Errorf("sessions.harness CHECK is missing harness %q — the migration that widens it silently no-opped; schema:\n%s", h, schema)
		}
	}
}

func TestMigration0024UpgradesExistingSessions(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "ao.db")+pragmas)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	upTo(t, db, 23)
	if _, err := db.Exec(`
		INSERT INTO projects (id, path, registered_at)
		VALUES ('demo', '/tmp/demo', '2026-07-13T00:00:00Z');
		INSERT INTO sessions (
			id, project_id, num, issue_id, harness, activity_last_at,
			created_at, updated_at
		) VALUES (
			'demo-1', 'demo', 1, 'T001', 'codex', '2026-07-13T00:00:00Z',
			'2026-07-13T00:00:00Z', '2026-07-13T00:00:00Z'
		);`); err != nil {
		t.Fatalf("seed pre-0024 database: %v", err)
	}

	upTo(t, db, 24)

	var issueID, harness string
	if err := db.QueryRow(
		"SELECT issue_id, harness FROM sessions WHERE id = 'demo-1'",
	).Scan(&issueID, &harness); err != nil {
		t.Fatalf("read retained session: %v", err)
	}
	if issueID != "T001" || harness != "codex" {
		t.Fatalf("retained session = (%q, %q), want (T001, codex)", issueID, harness)
	}

	if _, err := db.Exec(`
		INSERT INTO sessions (
			id, project_id, num, issue_id, harness, activity_last_at,
			created_at, updated_at
		) VALUES (
			'demo-2', 'demo', 2, 'T002', 'external', '2026-07-13T00:00:00Z',
			'2026-07-13T00:00:00Z', '2026-07-13T00:00:00Z'
		)`); err != nil {
		t.Fatalf("insert external session after upgrade: %v", err)
	}
}
