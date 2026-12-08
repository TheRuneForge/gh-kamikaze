package app

import (
	"strings"
	"testing"
)

func TestValidateCommitMessage(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		bad  bool
	}{
		{name: "valid subject and body", in: "feat(ci): verify workflow lockfiles\n\nCheck the generated lockfile in CI.", want: "feat(ci): verify workflow lockfiles\n\nCheck the generated lockfile in CI."},
		{name: "valid breaking change", in: "feat(api)!: remove legacy endpoint", want: "feat(api)!: remove legacy endpoint"},
		{name: "non conventional", in: "Updated some files", bad: true},
		{name: "subject too long", in: "feat: " + strings.Repeat("a", 67), bad: true},
		{name: "body line too long", in: "fix: repair retry handling\n" + strings.Repeat("a", 101), bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateCommitMessage(tt.in)
			if tt.bad && err == nil {
				t.Fatalf("expected error, got %q", got)
			}
			if !tt.bad && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.bad && got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSlugFromSubject(t *testing.T) {
	got := slugFromSubject("feat(workflows): Add Actions lockfile verification")
	want := "add-actions-lockfile-verification"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestValidateBranch(t *testing.T) {
	for _, branch := range []string{"kamikaze/fix-retry-loop", "feature/add-lockfile"} {
		if err := validateBranch(branch); err != nil {
			t.Errorf("%q should be accepted: %v", branch, err)
		}
	}
	for _, branch := range []string{"", "-bad", "bad branch", "bad..branch", "bad//branch", "bad\\branch"} {
		if err := validateBranch(branch); err == nil {
			t.Errorf("%q should be rejected", branch)
		}
	}
}

func TestGenerateLocalCommitMessage(t *testing.T) {
	tests := []struct {
		name string
		diff string
		want string
	}{
		{
			name: "two root files",
			diff: "diff --git a/tracked.txt b/tracked.txt\n--- a/tracked.txt\n+++ b/tracked.txt\n@@ -1 +1 @@\n-base\n+changed\ndiff --git a/untracked.txt b/untracked.txt\nnew file mode 100644\n",
			want: "chore: update tracked.txt and untracked.txt",
		},
		{
			name: "workflow change",
			diff: "diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml\n",
			want: "ci(workflows): update ci.yml",
		},
		{
			name: "documentation change",
			diff: "diff --git a/docs/guide.md b/docs/guide.md\n",
			want: "docs(docs): update guide.md",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateLocalCommitMessage(tt.diff)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if _, err := validateCommitMessage(got); err != nil {
				t.Fatalf("generated message is invalid: %v", err)
			}
		})
	}
}

func TestGenerateLocalCommitMessageRejectsUnrecognizedDiff(t *testing.T) {
	if _, err := generateLocalCommitMessage("not a git diff"); err == nil {
		t.Fatal("expected an error for a diff without file headers")
	}
}
