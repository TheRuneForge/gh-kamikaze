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
	script := "#!/bin/sh\n{ pwd; printf '[%s]\\n' \"$@\"; } >\"$CLAUDE_LOG\"\necho 'fix: test'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLAUDE_LOG", log)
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
	for _, want := range []string{"[--tools]\n[]\n", "[--setting-sources]\n[user]\n", "[--strict-mcp-config]"} {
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
