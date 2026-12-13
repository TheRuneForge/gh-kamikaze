package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[0]) {
	case "gh":
		os.Exit(runFixtureGH(os.Args[1:]))
	case "claude":
		os.Exit(runFixtureClaude())
	default:
		os.Exit(m.Run())
	}
}

func runFixtureGH(args []string) int {
	if err := logFixtureGHCommand(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "unexpected empty gh command")
		return 2
	}
	command := args[0]
	if len(args) >= 2 {
		command = strings.Join(args[:2], " ")
	}
	return dispatchFixtureGH(command, args)
}

func logFixtureGHCommand(args []string) error {
	logPath := os.Getenv("GH_LOG")
	if logPath == "" {
		return nil
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	_, err = fmt.Fprintln(log, strings.Join(args, " "))
	return err
}

func dispatchFixtureGH(command string, args []string) int {
	switch command {
	case "auth status":
		fmt.Println("Logged in")
	case "actions-importer update":
		fmt.Println("Actions Importer updated")
	case "actions-lock":
		return runFixtureActionsLock()
	case "actions-lock --verify":
		return verifyFixtureActionsLock()
	case "pr create":
		fmt.Println("https://github.com/acme/demo/pull/42")
	case "pr merge":
		return runFixturePRMerge()
	default:
		fmt.Fprintf(os.Stderr, "unexpected gh args: %s\\n", strings.Join(args, " "))
		return 2
	}
	return 0
}

func runFixtureActionsLock() int {
	path := filepath.Join(".github", "workflows", "actions.lock")
	if os.Getenv("GH_DELETE_ACTIONS_LOCK") == "1" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		return 0
	}
	content := os.Getenv("GH_ACTIONS_LOCK_CONTENT")
	if content == "" {
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func verifyFixtureActionsLock() int {
	if os.Getenv("GH_FAIL_ACTIONS_LOCK_VERIFY") == "1" {
		fmt.Fprintln(os.Stderr, "simulated Actions Lock verification failure")
		return 1
	}
	if os.Getenv("GH_MUTATE_LOCK_DURING_VERIFY") == "1" {
		path := filepath.Join(".github", "workflows", "actions.lock")
		if err := os.WriteFile(path, []byte("mutated during verification\\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	if os.Getenv("GH_MUTATE_WORKFLOW_DURING_VERIFY") == "1" {
		path := filepath.Join(".github", "workflows", "ci.yml")
		if err := os.WriteFile(path, []byte("name: changed during verification\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	return 0
}

func runFixturePRMerge() int {
	if os.Getenv("GH_FAIL_MERGE") == "1" {
		fmt.Fprintln(os.Stderr, "simulated merge setup failure")
		return 1
	}
	fmt.Println("Auto-merge enabled")
	return 0
}

func runFixtureClaude() int {
	if logPath := os.Getenv("CLAUDE_LOG"); logPath != "" {
		if err := os.WriteFile(logPath, []byte("called"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Print("chore: update tracked.txt and untracked.txt\n\nAutomate the local changes to pull request flow.\n")
	return 0
}

func TestVerifyMaintenanceSnapshotAllowsOnlyWorkflowDependencyUpdates(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	lockfile := filepath.Join(repo, ".github", "workflows", "actions.lock")
	if err := os.MkdirAll(filepath.Dir(workflow), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@v1\n")
	writeFile(t, lockfile, "version: v0.0.3\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(repo, "commit", "-m", "test: create reviewed workflow snapshot"); err != nil {
		t.Fatal(err)
	}
	reviewedTree, err := runGit(repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567\n")
	writeFile(t, lockfile, "version: v0.0.3\ndependencies: {}\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	maintenanceTree, err := runGit(repo, "write-tree")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyMaintenanceSnapshot(context.Background(), repo, reviewedTree, maintenanceTree); err != nil {
		t.Fatalf("dependency-only maintenance changes should be accepted: %v", err)
	}
}

func TestVerifyMaintenanceSnapshotRejectsUnrelatedConcurrentWorkflowEdits(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@v1\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(repo, "commit", "-m", "test: create reviewed workflow snapshot"); err != nil {
		t.Fatal(err)
	}
	reviewedTree, err := runGit(repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, workflow, "name: Changed concurrently\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	maintenanceTree, err := runGit(repo, "write-tree")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyMaintenanceSnapshot(context.Background(), repo, reviewedTree, maintenanceTree); err == nil {
		t.Fatal("unrelated workflow edits should be rejected")
	}
}

func TestVerifyMaintenanceSnapshotRejectsUnrelatedFiles(t *testing.T) {
	repo, _, _ := setupFixture(t)
	writeFile(t, filepath.Join(repo, "README.md"), "reviewed\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(repo, "commit", "-m", "test: create reviewed snapshot"); err != nil {
		t.Fatal(err)
	}
	reviewedTree, err := runGit(repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "README.md"), "changed concurrently\n")
	if _, err := runGit(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	maintenanceTree, err := runGit(repo, "write-tree")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyMaintenanceSnapshot(context.Background(), repo, reviewedTree, maintenanceTree); err == nil {
		t.Fatal("unrelated file changes should be rejected")
	}
}

func TestValidateRunChangesSkipsEmptyActionsLockRepositories(t *testing.T) {
	repo, _, _ := setupFixture(t)
	runActionsLock, err := validateRunChanges(context.Background(), repo, true)
	if !errors.Is(err, ErrNoChanges) {
		t.Fatalf("validateRunChanges() error = %v, want ErrNoChanges", err)
	}
	if runActionsLock {
		t.Fatal("Actions Lock should be skipped when no workflows or lockfile exist")
	}
}

func TestValidateRunChangesRejectsLocalActionMigration(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: ./actions/local\n")
	action := filepath.Join(repo, "actions", "local", "action.yml")
	if err := os.MkdirAll(filepath.Dir(action), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, action, "name: local\nruns:\n  using: composite\n  steps: []\n")
	runActionsLock, err := validateRunChanges(context.Background(), repo, true)
	if err == nil || !strings.Contains(err.Error(), "separate review") {
		t.Fatalf("expected local action migration to be rejected, got run=%v err=%v", runActionsLock, err)
	}
	if runActionsLock {
		t.Fatal("Actions Lock must not run when local action migration would need separate review")
	}
}

func TestRepositoryFilePathRejectsTraversalAndSymlinks(t *testing.T) {
	root := t.TempDir()
	if _, err := repositoryFilePath(root, "../outside.yml"); err == nil {
		t.Fatal("repositoryFilePath should reject parent-directory traversal")
	}
	outside := filepath.Join(t.TempDir(), "outside.yml")
	if err := os.WriteFile(outside, []byte("name: outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, err := repositoryFilePath(root, filepath.Join(".github", "workflows", "ci.yml")); err == nil {
		t.Fatal("repositoryFilePath should reject a symlinked workflow file")
	}
}

func TestValidateRunChangesAllowsLocalReusableWorkflow(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  build:\n    uses: ./.github/workflows/build.yml\n")
	lockfile := filepath.Join(repo, ".github", "workflows", "actions.lock")
	writeFile(t, lockfile, "version: v0.0.3\n")
	runActionsLock, err := validateRunChanges(context.Background(), repo, true)
	if err != nil || !runActionsLock {
		t.Fatalf("local reusable workflows should remain eligible for Actions Lock: run=%v err=%v", runActionsLock, err)
	}
}

func TestHasLocalActionReferencesDetectsCompositeActionDefinitions(t *testing.T) {
	repo, _, _ := setupFixture(t)
	action := filepath.Join(repo, "actions", "composite", "action.yml")
	if err := os.MkdirAll(filepath.Dir(action), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, action, "name: composite\nruns:\n  using: composite\n  steps:\n    - uses: ./actions/shared\n")
	sharedAction := filepath.Join(repo, "actions", "shared", "action.yml")
	if err := os.MkdirAll(filepath.Dir(sharedAction), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, sharedAction, "name: shared\nruns:\n  using: composite\n  steps: []\n")
	found, err := hasLocalActionReferences(context.Background(), repo)
	if err != nil {
		t.Fatalf("hasLocalActionReferences() error: %v", err)
	}
	if !found {
		t.Fatal("expected local reference in composite action definition to be detected")
	}
}

func TestHasLocalActionReferencesSkipsTrackedFilesDeletedAfterListing(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs: {}\n")
	mustGit(t, repo, "add", ".github/workflows/ci.yml")
	if err := os.Remove(workflow); err != nil {
		t.Fatal(err)
	}
	found, err := hasLocalActionReferences(context.Background(), repo)
	if err != nil {
		t.Fatalf("deleted tracked workflow should be skipped, got %v", err)
	}
	if found {
		t.Fatal("deleted workflow unexpectedly contained a local action reference")
	}
}

func TestBatchActionsLockPreflightContinuesAfterRepositoryInspectionError(t *testing.T) {
	invalid := t.TempDir()
	writeFile(t, filepath.Join(invalid, ".github"), "not a directory")
	valid, _, _ := setupFixture(t)
	workflow := filepath.Join(valid, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs: {}\n")
	got := firstRepositoryWithActionsLockInputs([]string{invalid, valid})
	if got != valid {
		t.Fatalf("firstRepositoryWithActionsLockInputs() = %q, want %q", got, valid)
	}
}

func TestHasLocalActionReferencesAllowsRemoteActions(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@v4\n")
	found, err := hasLocalActionReferences(context.Background(), repo)
	if err != nil {
		t.Fatalf("hasLocalActionReferences() error: %v", err)
	}
	if found {
		t.Fatal("remote action reference must not be classified as local")
	}
}

func TestRunCreatesBranchCommitPRAndAutoMerge(t *testing.T) {
	repo, remote, bin := setupFixture(t)
	if err := os.Remove(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	prepareRunFixtureChanges(t, repo)

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	if err := a.Run(context.Background(), Options{Yes: true, Remote: "origin"}); err != nil {
		t.Fatalf("Run() error: %v\n%s", err, output.String())
	}
	assertRunCommit(t, repo)
	assertRunRemoteBranch(t, remote)
	assertRunPullRequest(t, logPath, output.String())
}

func prepareRunFixtureChanges(t *testing.T, repo string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, "tracked.txt"), "base\nchanged\n")
	writeFile(t, filepath.Join(repo, "untracked.txt"), "new file\n")
	if _, err := runGit(repo, "add", "tracked.txt"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "tracked.txt"), "base\nchanged again\n")
}

func assertRunCommit(t *testing.T, repo string) {
	t.Helper()
	branch, err := runGit(repo, "branch", "--show-current")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(branch) != "kamikaze/update-tracked-txt-and-untracked-txt" {
		t.Fatalf("unexpected branch: %q", branch)
	}
	subject, err := runGit(repo, "log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(subject) != "chore: update tracked.txt and untracked.txt" {
		t.Fatalf("unexpected commit subject: %q", subject)
	}
	if _, err := runGit(repo, "show", "HEAD:untracked.txt"); err != nil {
		t.Fatalf("untracked file was not committed: %v", err)
	}
}

func assertRunRemoteBranch(t *testing.T, remote string) {
	t.Helper()
	cmd := exec.Command("git", "--git-dir", remote, "branch", "--list", "kamikaze/update-tracked-txt-and-untracked-txt")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("inspect bare remote branches: %v\n%s", err, output)
	}
	if strings.TrimSpace(string(output)) == "" {
		t.Fatal("new branch was not pushed")
	}
}

func assertRunPullRequest(t *testing.T, logPath, output string) {
	t.Helper()
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	gotCalls := string(calls)
	if !strings.Contains(gotCalls, "pr create --fill-verbose --base main") {
		t.Fatalf("PR was not created with autofill: %s", gotCalls)
	}
	if !strings.Contains(gotCalls, "--squash --auto --delete-branch") {
		t.Fatalf("squash auto-merge was not requested: %s", gotCalls)
	}
	if !strings.Contains(output, "https://github.com/acme/demo/pull/42") {
		t.Fatalf("PR URL missing from output: %s", output)
	}
}

func TestDryRunDoesNotChangeRepositoryOrIndex(t *testing.T) {
	repo, _, bin := setupFixture(t)
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeFile(t, filepath.Join(repo, "tracked.txt"), "staged change\n")
	if _, err := runGit(repo, "add", "tracked.txt"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "tracked.txt"), "staged plus unstaged change\n")
	writeFile(t, filepath.Join(repo, "pending.txt"), "pending\n")
	before, err := runGit(repo, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	if err := a.Run(context.Background(), Options{DryRun: true, Remote: "origin"}); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	after, err := runGit(repo, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("dry-run changed Git state:\nbefore: %q\nafter:  %q", before, after)
	}
	branch, err := runGit(repo, "branch", "--show-current")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(branch) != "main" {
		t.Fatalf("dry-run changed branch to %q", branch)
	}
}

func TestRunReportsAutoMergeFailureWithoutLosingPR(t *testing.T) {
	repo, _, bin := setupFixture(t)
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	t.Setenv("GH_FAIL_MERGE", "1")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "updated\n")

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err = a.Run(context.Background(), Options{Yes: true, Remote: "origin"})
	if err == nil || !strings.Contains(err.Error(), "https://github.com/acme/demo/pull/42") {
		t.Fatalf("expected merge failure to preserve and report PR URL, got %v", err)
	}
	if _, err := runGit(repo, "rev-parse", "--verify", "HEAD"); err != nil {
		t.Fatalf("local commit was lost: %v", err)
	}
	log, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(log), "pr create --fill-verbose --base main") {
		t.Fatalf("PR creation was not attempted: %s", log)
	}
	if !strings.Contains(string(log), "pr merge https://github.com/acme/demo/pull/42 --squash --auto --delete-branch") {
		t.Fatalf("merge setup was not attempted: %s", log)
	}
}

func TestManualMessageDoesNotRequireClaude(t *testing.T) {
	repo, _, bin := setupFixture(t)
	if err := os.Remove(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "manual message path\n")

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err = a.Run(context.Background(), Options{Yes: true, Remote: "origin", Message: "fix(cli): support manual commit messages", NoAutoMerge: true})
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	subject, err := runGit(repo, "log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(subject) != "fix(cli): support manual commit messages" {
		t.Fatalf("unexpected subject: %q", subject)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "pr merge") {
		t.Fatalf("auto-merge should not be requested: %s", log)
	}
}

func setupFixture(t *testing.T) (repo, remote, bin string) {
	t.Helper()
	root := t.TempDir()
	repo = filepath.Join(root, "repo")
	remote = filepath.Join(root, "remote.git")
	bin = filepath.Join(root, "bin")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "init", "-b", "main")
	mustGit(t, repo, "config", "user.name", "Kamikaze Test")
	mustGit(t, repo, "config", "user.email", "kamikaze@example.invalid")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "base\n")
	mustGit(t, repo, "add", "tracked.txt")
	mustGit(t, repo, "commit", "-m", "chore: initial fixture")
	mustGit(t, root, "init", "--bare", remote)
	mustGit(t, repo, "remote", "add", "origin", remote)
	mustGit(t, repo, "push", "-u", "origin", "main")
	mustGit(t, repo, "remote", "set-head", "origin", "main")

	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gh", "claude"} {
		if err := os.Symlink(testBinary, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	return repo, remote, bin
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := runGit(dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func runGit(dir string, args ...string) (string, error) {
	cmdArgs := args
	if len(args) > 0 && args[0] == "--git-dir" {
		cmdArgs = args
	}
	cmd := exec.Command("git", cmdArgs...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunParsesQuotedAndUnicodeChangedPaths(t *testing.T) {
	repo, _, bin := setupFixture(t)
	if err := os.Remove(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_LOG", filepath.Join(t.TempDir(), "gh.log"))

	if err := os.MkdirAll(filepath.Join(repo, "a b"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "a b", "file name.txt"), "space in path\n")
	writeFile(t, filepath.Join(repo, "a b", "café.txt"), "unicode in path\n")

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	if err := a.Run(context.Background(), Options{Yes: true, Remote: "origin", NoAutoMerge: true}); err != nil {
		t.Fatalf("Run() error: %v\n%s", err, output.String())
	}

	subject, err := runGit(repo, "log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(subject), "chore(a-b): update café.txt and file name.txt"; got != want {
		t.Fatalf("unexpected commit subject: got %q, want %q", got, want)
	}
	for _, name := range []string{"a b/file name.txt", "a b/café.txt"} {
		if _, err := runGit(repo, "cat-file", "-e", "HEAD:"+name); err != nil {
			t.Errorf("changed path %q was not committed: %v", name, err)
		}
	}
}

func prepareActionsLockFixture(t *testing.T, repo string) {
	t.Helper()
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	lockfile := filepath.Join(repo, ".github", "workflows", "actions.lock")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@v1\n")
	writeFile(t, lockfile, "version: v0.0.3\n")
}

func TestRunActionsLockCommitsExactlyTheVerifiedLockfile(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	verifiedContent := "version: v0.0.3\ndependencies: {}\n"
	t.Setenv("GH_ACTIONS_LOCK_CONTENT", verifiedContent)

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	if err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo); err != nil {
		t.Fatalf("runAt() error: %v\n%s", err, output.String())
	}
	committed, err := runGit(repo, "show", "HEAD:.github/workflows/actions.lock")
	if err != nil {
		t.Fatal(err)
	}
	if committed != verifiedContent {
		t.Fatalf("committed lockfile = %q, want verified bytes %q", committed, verifiedContent)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	commands := string(log)
	verifyAt := strings.Index(commands, "actions-lock --verify")
	prAt := strings.Index(commands, "pr create")
	if verifyAt < 0 || prAt < 0 || verifyAt > prAt {
		t.Fatalf("expected verification before PR creation; gh log: %s", commands)
	}
}

func TestRunActionsLockCanRemoveLastLockfile(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_DELETE_ACTIONS_LOCK", "1")
	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo)
	if err != nil {
		t.Fatalf("runAt() should commit a verified last-lockfile deletion: %v\n%s", err, output.String())
	}
	if _, err := os.Stat(filepath.Join(repo, ".github", "workflows", "actions.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("actions.lock still exists or could not be inspected: %v", err)
	}
	if _, err := runGit(repo, "show", "HEAD:.github/workflows/actions.lock"); err == nil {
		t.Fatal("deleted actions.lock was unexpectedly committed")
	}
}

func TestRunActionsLockVerificationFailurePreservesBranchWithoutCommit(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	t.Setenv("GH_ACTIONS_LOCK_CONTENT", "version: v0.0.3\ndependencies: {}\n")
	t.Setenv("GH_FAIL_ACTIONS_LOCK_VERIFY", "1")
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo)
	if err == nil || !strings.Contains(err.Error(), "verify Actions Lock") {
		t.Fatalf("runAt() error = %v, want Actions Lock verification failure", err)
	}
	if got := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD")); got != startSHA {
		t.Fatalf("HEAD moved to %s; verification failure must not commit", got)
	}
	if branch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current")); !strings.HasPrefix(branch, "kamikaze/") {
		t.Fatalf("temporary branch %q was not preserved", branch)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "pr create") {
		t.Fatalf("PR was created after verification failed: %s", log)
	}
}

func TestRunActionsLockRejectsWorkflowMutationDuringVerification(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_ACTIONS_LOCK_CONTENT", "version: v0.0.3\ndependencies: {}\n")
	t.Setenv("GH_MUTATE_WORKFLOW_DURING_VERIFY", "1")
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo)
	if err == nil || !strings.Contains(err.Error(), "workflow files changed during Actions Lock verification") {
		t.Fatalf("runAt() error = %v, want workflow mutation detection\n%s", err, output.String())
	}
	if got := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD")); got != startSHA {
		t.Fatalf("HEAD moved to %s; mutated workflow must not be committed", got)
	}
}

func TestRunActionsLockRejectsLockfileMutationDuringVerification(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	t.Setenv("GH_ACTIONS_LOCK_CONTENT", "version: v0.0.3\ndependencies: {}\n")
	t.Setenv("GH_MUTATE_LOCK_DURING_VERIFY", "1")
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo)
	if err == nil || !strings.Contains(err.Error(), "staged Actions Lock file differs from the verified file") {
		t.Fatalf("runAt() error = %v, want lockfile mutation detection", err)
	}
	if got := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD")); got != startSHA {
		t.Fatalf("HEAD moved to %s; mutated lockfile must not be committed", got)
	}
	if branch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current")); !strings.HasPrefix(branch, "kamikaze/") {
		t.Fatalf("temporary branch %q was not preserved", branch)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "pr create") {
		t.Fatalf("PR was created after lockfile mutation: %s", log)
	}
}

func TestRunSkipsActionsLockWhenNoWorkflowInputsOrLockfileExist(t *testing.T) {
	repo, _, bin := setupFixture(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logPath := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logPath)
	mustGit(t, repo, "update-ref", "-d", "refs/remotes/origin/main")

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err := a.runAt(context.Background(), Options{ActionLock: true, Yes: true, Remote: "origin", NoAutoMerge: true}, repo)
	if err != ErrNoChanges {
		t.Fatalf("runAt() error = %v, want ErrNoChanges", err)
	}
	log, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.Contains(string(log), "actions-importer update") || strings.Contains(string(log), "actions-lock") {
		t.Fatalf("Actions Lock ran without workflow inputs: %s", log)
	}
}

func TestRunCleanRepositorySkipsAICommitMessageGeneration(t *testing.T) {
	repo, _, bin := setupFixture(t)
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	claudeLog := filepath.Join(t.TempDir(), "claude.log")
	t.Setenv("CLAUDE_LOG", claudeLog)
	mustGit(t, repo, "update-ref", "-d", "refs/remotes/origin/main")

	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	err = a.runAt(context.Background(), Options{AI: true, Base: "main", NoAutoMerge: true}, repo)
	if err != ErrNoChanges {
		t.Fatalf("runAt() error = %v, want ErrNoChanges", err)
	}
	if _, err := os.Stat(claudeLog); err == nil {
		t.Fatal("AI commit-message generation ran for a clean repository")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestResolveRunBaseTreatsWhitespaceAsInferred(t *testing.T) {
	repo, _, _ := setupFixture(t)
	branch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current"))
	mustGit(t, repo, "update-ref", "-d", "refs/remotes/origin/main")
	_, _, err := resolveRunBase(context.Background(), repo, "origin", branch, "   ")
	if err == nil || !strings.Contains(err.Error(), "remote-tracking branch origin/main is missing") {
		t.Fatalf("resolveRunBase() error = %v, want missing inferred tracking branch", err)
	}
}

func TestCleanupEmptyMaintenanceBranchPreservesChangedTip(t *testing.T) {
	repo, _, _ := setupFixture(t)
	originalBranch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current"))
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	branch := "kamikaze/maintenance"
	mustGit(t, repo, "switch", "-c", branch)
	writeFile(t, filepath.Join(repo, "maintenance.txt"), "concurrent change\n")
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-m", "test: advance maintenance branch")
	advancedSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))

	err := cleanupEmptyMaintenanceBranch(context.Background(), runPlan{
		root: repo, branchNow: originalBranch, branch: branch, branchStartSHA: startSHA,
	})
	if err == nil {
		t.Fatal("cleanup should preserve a branch whose tip changed")
	}
	currentBranch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current"))
	if currentBranch != originalBranch {
		t.Fatalf("current branch = %q, want %q", currentBranch, originalBranch)
	}
	retainedSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", gitHeadsPrefix+branch))
	if retainedSHA != advancedSHA {
		t.Fatalf("retained branch SHA = %q, want %q", retainedSHA, advancedSHA)
	}
}

func TestCleanupEmptyMaintenanceBranchPreservesUnmergedTip(t *testing.T) {
	repo, _, _ := setupFixture(t)
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	branch := "kamikaze/maintenance"
	mustGit(t, repo, "branch", branch)
	mustGit(t, repo, "switch", "--orphan", "unrelated")
	writeFile(t, filepath.Join(repo, "unrelated.txt"), "unrelated history\n")
	mustGit(t, repo, "add", "unrelated.txt")
	mustGit(t, repo, "commit", "-m", "test: create unrelated history")

	err := cleanupEmptyMaintenanceBranch(context.Background(), runPlan{
		root: repo, branchNow: "unrelated", branch: branch, branchStartSHA: startSHA,
	})
	if err == nil || !strings.Contains(err.Error(), "not safely merged") {
		t.Fatalf("cleanup error = %v, want unmerged branch preservation", err)
	}
	if got := strings.TrimSpace(mustGit(t, repo, "rev-parse", gitHeadsPrefix+branch)); got != startSHA {
		t.Fatalf("unmerged temporary branch tip = %s, want preserved %s", got, startSHA)
	}
}

func TestCleanupEmptyMaintenanceBranchDeletesUnchangedTip(t *testing.T) {
	repo, _, _ := setupFixture(t)
	originalBranch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current"))
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	branch := "kamikaze/maintenance"
	mustGit(t, repo, "switch", "-c", branch)

	err := cleanupEmptyMaintenanceBranch(context.Background(), runPlan{
		root: repo, branchNow: originalBranch, branch: branch, branchStartSHA: startSHA,
	})
	if err != ErrNoChanges {
		t.Fatalf("cleanup error = %v, want ErrNoChanges", err)
	}
	if _, err := runGit(repo, "show-ref", "--verify", "--quiet", gitHeadsPrefix+branch); err == nil {
		t.Fatal("unchanged temporary branch was not deleted")
	}
}

func TestVerifyMaintenanceSnapshotRejectsRenameIntoActionsLock(t *testing.T) {
	repo, _, _ := setupFixture(t)
	mustGit(t, repo, "config", "diff.renames", "true")
	writeFile(t, filepath.Join(repo, "README.md"), "identical content\n")
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-m", "test: create reviewed snapshot")
	reviewedTree := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD^{tree}"))
	mustGit(t, repo, "rm", "README.md")
	lockfile := filepath.Join(repo, ".github", "workflows", "actions.lock")
	if err := os.MkdirAll(filepath.Dir(lockfile), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, lockfile, "identical content\n")
	mustGit(t, repo, "add", "-A")
	maintenanceTree := strings.TrimSpace(mustGit(t, repo, "write-tree"))
	if err := verifyMaintenanceSnapshot(context.Background(), repo, reviewedTree, maintenanceTree); err == nil {
		t.Fatal("renaming an unrelated file into actions.lock should be rejected")
	}
}

func TestCleanupEmptyMaintenanceBranchPreservesBranchCheckedOutInOtherWorktree(t *testing.T) {
	repo, _, _ := setupFixture(t)
	originalBranch := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current"))
	startSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	branch := "kamikaze/maintenance"
	mustGit(t, repo, "branch", branch)
	otherWorktree := filepath.Join(t.TempDir(), "other-worktree")
	mustGit(t, repo, "worktree", "add", otherWorktree, branch)

	err := cleanupEmptyMaintenanceBranch(context.Background(), runPlan{
		root: repo, branchNow: originalBranch, branch: branch, branchStartSHA: startSHA,
	})
	if err == nil {
		t.Fatal("cleanup should preserve a branch checked out in another worktree")
	}
	retainedSHA := strings.TrimSpace(mustGit(t, repo, "rev-parse", gitHeadsPrefix+branch))
	if retainedSHA != startSHA {
		t.Fatalf("retained branch SHA = %q, want %q", retainedSHA, startSHA)
	}
}

func TestPreserveWorkflowUseCommentsRestoresDroppedInlineComment(t *testing.T) {
	reviewed := "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@v4 # pinned for stability\n"
	maintained := "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567\n"
	want := "name: CI\njobs:\n  test:\n    steps:\n      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567 # pinned for stability\n"
	if got := preserveWorkflowUseComments(reviewed, maintained); got != want {
		t.Fatalf("preserveWorkflowUseComments() = %q, want %q", got, want)
	}
}

func TestRestoreBranchRefIfAbsentDoesNotReplaceConcurrentRef(t *testing.T) {
	repo, _, _ := setupFixture(t)
	ref := gitHeadsPrefix + "kamikaze/recreated"
	mustGit(t, repo, "commit", "--allow-empty", "-m", "test: create second fixture commit")
	original := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	other := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD^"))
	mustGit(t, repo, "update-ref", ref, other)
	if err := restoreBranchRefIfAbsent(context.Background(), repo, ref, original); err == nil {
		t.Fatal("create-only restore should reject an existing concurrent ref")
	}
	if got := strings.TrimSpace(mustGit(t, repo, "rev-parse", ref)); got != other {
		t.Fatalf("concurrent ref was overwritten: got %s, want %s", got, other)
	}
}

func TestVerifyMaintenanceSnapshotRejectsWorkflowModeChanges(t *testing.T) {
	repo, _, _ := setupFixture(t)
	workflow := filepath.Join(repo, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflow, "name: CI\njobs:\n  test:\n")
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-m", "test: create reviewed workflow")
	reviewedTree := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD^{tree}"))
	mustGit(t, repo, "update-index", "--chmod=+x", "--", filepath.ToSlash(filepath.Join(".github", "workflows", "ci.yml")))
	maintenanceTree := strings.TrimSpace(mustGit(t, repo, "write-tree"))
	if err := verifyMaintenanceSnapshot(context.Background(), repo, reviewedTree, maintenanceTree); err == nil {
		t.Fatal("workflow executable-bit changes should be rejected")
	}
}
