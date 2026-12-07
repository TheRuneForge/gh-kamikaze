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
