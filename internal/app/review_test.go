package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Claude får inte startas i det granskade repot, där dess hooks skulle köras.
func TestGenerateAICommitMessageRunsIsolated(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "claude.log")
	script := "#!/bin/sh\n{ pwd; printf '[%s]\\n' \"$@\" \"attachments=$CLAUDE_CODE_DISABLE_ATTACHMENTS\" \"gitdir=$GIT_DIR\"; } >\"$CLAUDE_LOG\"\necho 'fix: test'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLAUDE_LOG", log)
	t.Setenv("GIT_DIR", "/reviewed/.git")
	if _, err := generateAICommitMessage(context.Background(), "diff"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	if strings.HasPrefix(string(got), cwd+"\n") || !strings.Contains(string(got), "gh-kamikaze-ai-") {
		t.Errorf("claude did not run in an isolated directory: %s", got)
	}
	for _, want := range []string{"[--tools]\n[]\n", "[--setting-sources]\n[user]\n", "[--strict-mcp-config]", "[attachments=1]", "[gitdir=]"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("claude arguments lack %q: %s", want, got)
		}
	}
}

func TestConfirmRunListsNewFiles(t *testing.T) {
	var output strings.Builder
	a := &App{Out: &output}
	if err := a.confirmRun(runPlan{fileList: "A\t.env\n"}, Options{Yes: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "A\t.env") {
		t.Fatalf("confirmation does not list files: %s", output.String())
	}
}

func TestExplicitBaseCountsExistingCommits(t *testing.T) {
	repo, _, _ := setupFixture(t)
	base := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	mustGit(t, repo, "commit", "--allow-empty", "-m", "wip: local only")
	ahead, err := validateTrackingBase(context.Background(), repo, "origin", "main", "main", true, base)
	if err != nil || ahead != 1 {
		t.Fatalf("validateTrackingBase() = %d, %v; want 1", ahead, err)
	}
}

// runFixture kör verktyget i testrepot och lämnar utdata och anropen till gh.
func runFixture(t *testing.T, repo, bin string, opts Options) (string, string, error) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_LOG", log)
	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output, Err: &output}
	opts.Yes, opts.Remote, opts.Message = true, "origin", "fix: change the fixture"
	err := a.runAt(context.Background(), opts, repo)
	calls, _ := os.ReadFile(log)
	return output.String(), string(calls), err
}

func TestRunDoesNotPushWhatACommitHookAdds(t *testing.T) {
	repo, remote, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho x >added.txt\ngit add added.txt\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, calls, err := runFixture(t, repo, bin, Options{})
	if err == nil || !strings.Contains(err.Error(), "commit hook changed") {
		t.Fatalf("want a refusal, got %v", err)
	}
	if branches := mustGit(t, remote, "branch", "--list", "kamikaze/*"); branches != "" || strings.Contains(calls, "pr create") {
		t.Fatalf("unreviewed commit was published: %q %q", branches, calls)
	}
}

func TestRunHandlesSkipWorktreeAndForceAddedFiles(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, ".gitignore"), "ignored.txt\n")
	writeFile(t, filepath.Join(repo, "local.txt"), "shared\n")
	mustGit(t, repo, "add", ".gitignore", "local.txt")
	mustGit(t, repo, "commit", "-m", "chore: add files")
	mustGit(t, repo, "push", "origin", "main")
	writeFile(t, filepath.Join(repo, "local.txt"), "only mine\n")
	mustGit(t, repo, "update-index", "--skip-worktree", "local.txt")
	writeFile(t, filepath.Join(repo, "ignored.txt"), "forced\n")
	mustGit(t, repo, "add", "-f", "ignored.txt")
	output, _, err := runFixture(t, repo, bin, Options{})
	if err != nil {
		t.Fatalf("Run() error: %v\n%s", err, output)
	}
	if got := mustGit(t, repo, "show", "--name-only", "--format=", "HEAD"); got != "ignored.txt\n" {
		t.Fatalf("committed %q", got)
	}
}

func TestDryRunListsFilesOfLocalCommits(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "secret.env"), "x\n")
	mustGit(t, repo, "add", "secret.env")
	mustGit(t, repo, "commit", "-m", "chore: local only")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	output, _, err := runFixture(t, repo, bin, Options{DryRun: true})
	if err != nil || !strings.Contains(output, "A\tsecret.env") || !strings.Contains(output, "Existing commits included: 1") {
		t.Fatalf("err=%v output=%s", err, output)
	}
}

func TestRunLeavesUnprotectedPullRequestOpen(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	t.Setenv("GH_UNPROTECTED", "1")
	output, calls, err := runFixture(t, repo, bin, Options{})
	if err != nil || strings.Contains(calls, "pr merge") || !strings.Contains(output, "Auto-merge not enabled") {
		t.Fatalf("err=%v calls=%s output=%s", err, calls, output)
	}
}

func TestRunBindsAutoMergeToTheReviewedCommit(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	_, calls, err := runFixture(t, repo, bin, Options{})
	head := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	if err != nil || !strings.Contains(calls, "--match-head-commit "+head) {
		t.Fatalf("err=%v calls=%s", err, calls)
	}
}

// Hookar och vissa skal sätter GIT_DIR, som annars går före git -C.
func TestGitIgnoresInheritedRepositoryVariables(t *testing.T) {
	repo, _, _ := setupFixture(t)
	other, _, _ := setupFixture(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	got, err := gitOutput(context.Background(), repo, nil, "rev-parse", "--absolute-git-dir")
	want, _ := filepath.EvalSymlinks(filepath.Join(repo, ".git"))
	if err != nil || strings.TrimSpace(got) != want {
		t.Fatalf("git used %q, want %q (%v)", got, want, err)
	}
}

func TestProtectionIsReadFromThePullRequestRepository(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	_, calls, err := runFixture(t, repo, bin, Options{})
	if err != nil || !strings.Contains(calls, "api --hostname github.com --paginate repos/acme/demo/rules/branches/main") {
		t.Fatalf("err=%v calls=%s", err, calls)
	}
}

func TestQuietRunStillWarnsThatAutoMergeWasNotEnabled(t *testing.T) {
	repo, _, bin := setupFixture(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_UNPROTECTED", "1")
	t.Chdir(repo)
	var output, warnings strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output, Err: &warnings}
	err := a.Run(context.Background(), Options{Yes: true, Quiet: true, Remote: "origin", Message: "fix: change"})
	if err != nil || output.Len() != 0 || !strings.Contains(warnings.String(), "Auto-merge not enabled") {
		t.Fatalf("err=%v output=%q warnings=%q", err, output.String(), warnings.String())
	}
}

func TestPublishedFilesSkipWhatAMergeBroughtFromTheBase(t *testing.T) {
	repo, _, bin := setupFixture(t)
	mustGit(t, repo, "switch", "-c", "feature")
	writeFile(t, filepath.Join(repo, "mine.txt"), "x\n")
	mustGit(t, repo, "add", "mine.txt")
	mustGit(t, repo, "commit", "-m", "chore: mine")
	mustGit(t, repo, "switch", "main")
	writeFile(t, filepath.Join(repo, "theirs.txt"), "x\n")
	mustGit(t, repo, "add", "theirs.txt")
	mustGit(t, repo, "commit", "-m", "chore: theirs")
	mustGit(t, repo, "push", "origin", "main")
	mustGit(t, repo, "switch", "feature")
	mustGit(t, repo, "merge", "--no-edit", "main")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	output, _, err := runFixture(t, repo, bin, Options{DryRun: true, Base: "main"})
	if err != nil || !strings.Contains(output, "A\tmine.txt") || strings.Contains(output, "A\ttheirs.txt") {
		t.Fatalf("err=%v output=%s", err, output)
	}
}

func TestPublishedFilesShowWhatAMergeKeepingOurSideRemoves(t *testing.T) {
	repo, _, bin := setupFixture(t)
	mustGit(t, repo, "switch", "-c", "feature")
	mustGit(t, repo, "commit", "--allow-empty", "-m", "chore: mine")
	mustGit(t, repo, "switch", "main")
	writeFile(t, filepath.Join(repo, "theirs.txt"), "x\n")
	mustGit(t, repo, "add", "theirs.txt")
	mustGit(t, repo, "commit", "-m", "chore: theirs")
	mustGit(t, repo, "push", "origin", "main")
	mustGit(t, repo, "switch", "feature")
	mustGit(t, repo, "merge", "--no-edit", "-s", "ours", "main")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "changed\n")
	output, _, err := runFixture(t, repo, bin, Options{DryRun: true, Base: "main"})
	if err != nil || !strings.Contains(output, "D\ttheirs.txt") {
		t.Fatalf("err=%v output=%s", err, output)
	}
}

func TestMaintenanceRunCommitsTheConfirmedMessage(t *testing.T) {
	repo, _, bin := setupFixture(t)
	prepareActionsLockFixture(t, repo)
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-m", "chore: add workflow")
	mustGit(t, repo, "push", "origin", "main")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_LOG", filepath.Join(t.TempDir(), "gh.log"))
	t.Setenv("GH_ACTIONS_LOCK_CONTENT", "version: v0.0.3\ndependencies: {}\n")
	var output strings.Builder
	a := &App{In: strings.NewReader(""), Out: &output}
	opts := Options{ActionLock: true, AI: true, Yes: true, Remote: "origin", NoAutoMerge: true}
	if err := a.runAt(context.Background(), opts, repo); err != nil {
		t.Fatalf("runAt() error: %v\n%s", err, output.String())
	}
	if got := mustGit(t, repo, "log", "-1", "--format=%s"); got != "chore(actions): refresh workflow dependency lock\n" {
		t.Fatalf("committed %q", got)
	}
}

func TestHookRefusalQuotesBranchNames(t *testing.T) {
	if got, want := shellQuote("x;$(id)'y"), `'x;$(id)'\''y'`; got != want {
		t.Fatalf("shellQuote() = %s, want %s", got, want)
	}
}

// En commit som tillkommer efter kontrollen får inte följa med i pushen.
func TestPushSendsTheReviewedCommitOnly(t *testing.T) {
	repo, remote, bin := setupFixture(t)
	reviewed := strings.TrimSpace(mustGit(t, repo, "rev-parse", "HEAD"))
	mustGit(t, repo, "switch", "-c", "feature")
	mustGit(t, repo, "commit", "--allow-empty", "-m", "chore: added later")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_LOG", filepath.Join(t.TempDir(), "gh.log"))
	a := &App{Out: &strings.Builder{}}
	plan := runPlan{root: repo, remote: "origin", base: "main", branch: "feature"}
	if err := a.pushAndCreatePullRequest(context.Background(), plan, Options{NoAutoMerge: true}, reviewed); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(mustGit(t, remote, "rev-parse", "feature")); got != reviewed {
		t.Fatalf("pushed %s, want %s", got, reviewed)
	}
	if got := mustGit(t, repo, "rev-parse", "--abbrev-ref", "feature@{upstream}"); got != "origin/feature\n" {
		t.Fatalf("upstream = %q", got)
	}
}
