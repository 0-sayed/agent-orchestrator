package gitworktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestWorkspaceIntegrationCreateAndRestorePreserveSharedExclude(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	repo := setupOriginClone(t, git, tmp)
	exclude := gitCommonExcludePath(t, git, repo)
	if err := os.WriteFile(exclude, []byte("# keep this comment\n*.local"), 0o644); err != nil {
		t.Fatalf("seed exclude: %v", err)
	}

	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": repo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	cfg := ports.WorkspaceConfig{ProjectID: "proj", SessionID: "sess", Branch: "feature/exclude"}
	info, err := ws.Create(context.Background(), cfg)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	assertExcludeContent(t, exclude, "# keep this comment\n*.local\n.ao/\n")

	if _, err := ws.Create(context.Background(), cfg); err != nil {
		t.Fatalf("idempotent create: %v", err)
	}
	assertExcludeContent(t, exclude, "# keep this comment\n*.local\n.ao/\n")

	if err := os.WriteFile(exclude, []byte("# restored content\n"), 0o644); err != nil {
		t.Fatalf("reset exclude: %v", err)
	}
	if _, err := ws.Restore(context.Background(), cfg); err != nil {
		t.Fatalf("restore: %v", err)
	}
	assertExcludeContent(t, exclude, "# restored content\n.ao/\n")

	if err := ws.Destroy(context.Background(), info); err != nil {
		t.Fatalf("destroy: %v", err)
	}
}

func TestWorkspaceIntegrationCreateUsesActualGitCommonDir(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	repo := setupOriginClone(t, git, tmp)
	linked := filepath.Join(tmp, "linked-source")
	runGit(t, git, repo, "worktree", "add", "-b", "linked-source", linked, "main")
	exclude := gitCommonExcludePath(t, git, repo)
	baseline := readFile(t, exclude)

	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": linked},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	info, err := ws.Create(context.Background(), ports.WorkspaceConfig{
		ProjectID: "proj", SessionID: "sess", Branch: "feature/linked-exclude",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	assertExcludeContent(t, exclude, withAOExcluded(baseline))
	if _, err := os.Stat(filepath.Join(linked, ".git", "info", "exclude")); err == nil {
		t.Fatal("linked worktree-local exclude exists")
	}
	if err := ws.Destroy(context.Background(), info); err != nil {
		t.Fatalf("destroy: %v", err)
	}
}

func TestWorkspaceIntegrationCreateRollsBackWorktreeAndNewBranchWhenExcludeFails(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	repo := setupOriginClone(t, git, tmp)

	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": repo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	ws.run = func(ctx context.Context, binary string, args ...string) ([]byte, error) {
		if strings.Join(args, " ") == strings.Join(gitCommonDirArgs(repo), " ") {
			return []byte("\n"), nil
		}
		return runCommand(ctx, binary, args...)
	}
	cfg := ports.WorkspaceConfig{ProjectID: "proj", SessionID: "sess", Branch: "feature/create-rollback"}
	path, err := ws.managedPath(cfg)
	if err != nil {
		t.Fatalf("managed path: %v", err)
	}

	if _, err := ws.Create(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "empty path") {
		t.Fatalf("create error = %v, want exclude path resolution failure", err)
	}
	assertWorktreeAbsent(t, git, repo, path)
	assertBranchExists(t, git, repo, cfg.Branch, false)
}

func TestWorkspaceIntegrationRestoreRollsBackWorktreeButPreservesExistingBranchWhenExcludeFails(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	repo := setupOriginClone(t, git, tmp)
	branch := "feature/restore-rollback"
	runGit(t, git, repo, "branch", branch, "main")

	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": repo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	ws.run = func(ctx context.Context, binary string, args ...string) ([]byte, error) {
		if strings.Join(args, " ") == strings.Join(gitCommonDirArgs(repo), " ") {
			return []byte("\n"), nil
		}
		return runCommand(ctx, binary, args...)
	}
	cfg := ports.WorkspaceConfig{ProjectID: "proj", SessionID: "sess", Branch: branch}
	path, err := ws.restorePath(cfg)
	if err != nil {
		t.Fatalf("restore path: %v", err)
	}

	if _, err := ws.Restore(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "empty path") {
		t.Fatalf("restore error = %v, want exclude path resolution failure", err)
	}
	assertWorktreeAbsent(t, git, repo, path)
	assertBranchExists(t, git, repo, branch, true)
}

func TestWorkspaceIntegrationWorkspaceProjectExcludesAOInEveryRepo(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	rootFixture := filepath.Join(tmp, "root")
	childFixture := filepath.Join(tmp, "child")
	if err := os.MkdirAll(rootFixture, 0o755); err != nil {
		t.Fatalf("create root fixture: %v", err)
	}
	if err := os.MkdirAll(childFixture, 0o755); err != nil {
		t.Fatalf("create child fixture: %v", err)
	}
	rootRepo := setupOriginClone(t, git, rootFixture)
	childRepo := setupOriginClone(t, git, childFixture)
	rootExclude := gitCommonExcludePath(t, git, rootRepo)
	childExclude := gitCommonExcludePath(t, git, childRepo)
	rootBaseline := readFile(t, rootExclude)
	childBaseline := readFile(t, childExclude)

	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": rootRepo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	info, err := ws.CreateWorkspaceProject(context.Background(), ports.WorkspaceProjectConfig{
		ProjectID:    "proj",
		SessionID:    "sess",
		Branch:       "feature/workspace-project-exclude",
		RootRepoPath: rootRepo,
		Repos: []ports.WorkspaceProjectRepoConfig{{
			Name: "child", RelativePath: "services/child", RepoPath: childRepo,
		}},
	})
	if err != nil {
		t.Fatalf("create workspace project: %v", err)
	}

	assertExcludeContent(t, rootExclude, withAOExcluded(rootBaseline))
	assertExcludeContent(t, childExclude, withAOExcluded(childBaseline))
	if err := ws.DestroyWorkspaceProject(context.Background(), info); err != nil {
		t.Fatalf("destroy workspace project: %v", err)
	}
}

func TestEnsureAOExcludedSerializesConcurrentUpdates(t *testing.T) {
	git := requireGit(t)
	tmp := t.TempDir()
	repo := setupOriginClone(t, git, tmp)
	ws, err := New(Options{
		Binary:       git,
		ManagedRoot:  filepath.Join(tmp, "managed"),
		RepoResolver: StaticRepoResolver{"proj": repo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	const callers = 32
	start := make(chan struct{})
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- ws.ensureAOExcluded(context.Background(), repo)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("ensure exclude: %v", err)
		}
	}

	contents, err := os.ReadFile(gitCommonExcludePath(t, git, repo))
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	if count := strings.Count(string(contents), ".ao/\n"); count != 1 {
		t.Fatalf("exclude contains .ao/ %d times, want 1:\n%s", count, contents)
	}
}

func TestEnsureAOExcludedDoesNotAcceptWhitespacePrefixedPattern(t *testing.T) {
	repo := t.TempDir()
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		t.Fatalf("create exclude directory: %v", err)
	}
	if err := os.WriteFile(exclude, []byte(" .ao/\n"), 0o644); err != nil {
		t.Fatalf("seed exclude: %v", err)
	}
	ws, err := New(Options{
		ManagedRoot:  t.TempDir(),
		RepoResolver: StaticRepoResolver{"proj": repo},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	ws.run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if got := strings.Join(args, " "); got != strings.Join(gitCommonDirArgs(repo), " ") {
			t.Fatalf("git args = %q, want common-dir lookup", got)
		}
		return []byte(".git\n"), nil
	}

	if err := ws.ensureAOExcluded(context.Background(), repo); err != nil {
		t.Fatalf("ensure exclude: %v", err)
	}
	assertExcludeContent(t, exclude, " .ao/\n.ao/\n")
}

func gitCommonExcludePath(t *testing.T, git, repo string) string {
	t.Helper()
	cmd := exec.Command(git, "-C", repo, "rev-parse", "--git-common-dir")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("resolve git common dir: %v\n%s", err, out)
	}
	commonDir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(repo, commonDir)
	}
	return filepath.Join(filepath.Clean(commonDir), "info", "exclude")
}

func assertExcludeContent(t *testing.T, path, want string) {
	t.Helper()
	got := readFile(t, path)
	if string(got) != want {
		t.Fatalf("exclude = %q, want %q", got, want)
	}
}

func assertWorktreeAbsent(t *testing.T, git, repo, path string) {
	t.Helper()
	cmd := exec.Command(git, "-C", repo, "worktree", "list", "--porcelain")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list worktrees: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "worktree "+path+"\n") {
		t.Fatalf("worktree %q remains registered:\n%s", path, out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("worktree path stat error = %v, want not exist", err)
	}
}

func assertBranchExists(t *testing.T, git, repo, branch string, want bool) {
	t.Helper()
	err := exec.Command(git, "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).Run()
	if got := err == nil; got != want {
		t.Fatalf("branch %q exists = %v, want %v (show-ref error: %v)", branch, got, want, err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}
	return contents
}

func withAOExcluded(contents []byte) string {
	result := string(contents)
	if result != "" && !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	return result + ".ao/\n"
}
