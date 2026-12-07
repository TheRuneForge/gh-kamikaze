package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const maxPromptDiff = 250 * 1024

var conventionalSubject = regexp.MustCompile(`^[a-z][a-z0-9-]*(\([a-z0-9._/-]+\))?!?: .{1,72}$`)
var invalidBranchChars = regexp.MustCompile(`[^a-z0-9._/-]+`)
var repeatedSeparators = regexp.MustCompile(`[-/._]{2,}`)

func generateCommitMessage(ctx context.Context, diff string) (string, error) {
	if _, err := exec.LookPath("claude"); err != nil {
		return "", errors.New("Claude Code CLI not found; install `claude` or provide --message")
	}
	prompt := `Generate a high-quality Git commit message from the diff provided on standard input.

Requirements:
- Follow Conventional Commits.
- Use an appropriate type and optional scope.
- Subject must be imperative, informative, and at most 72 characters.
- Body should explain what changed and why, only where supported by the diff.
- Include relevant architectural or technical details when evident.
- Do not invent context, tests, motivations, or breaking changes.
- Output ONLY the commit message, with no Markdown fences or commentary.`
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "claude", "-p", prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.Stdin = strings.NewReader(diff)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("Claude commit-message generation failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	message := strings.TrimSpace(stdout.String())
	if message == "" {
		return "", errors.New("Claude returned an empty commit message; retry with --message")
	}
	return message, nil
}

func validateCommitMessage(message string) (string, error) {
	message = strings.ReplaceAll(strings.TrimSpace(message), "\r\n", "\n")
	message = strings.Trim(message, "`\n ")
	if message == "" {
		return "", errors.New("commit message is empty")
	}
	lines := strings.Split(message, "\n")
	subject := strings.TrimSpace(lines[0])
	lines[0] = subject
	if len([]rune(subject)) > 72 {
		return "", fmt.Errorf("commit subject is %d characters; maximum is 72", len([]rune(subject)))
	}
	if !conventionalSubject.MatchString(subject) {
		return "", fmt.Errorf("commit subject must follow Conventional Commits and be <=72 characters; got %q", subject)
	}
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimRight(lines[i], " \t")
		if len([]rune(lines[i])) > 100 {
			return "", fmt.Errorf("commit body line %d exceeds 100 characters", i+1)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func slugFromSubject(subject string) string {
	s := strings.ToLower(subject)
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = invalidBranchChars.ReplaceAllString(s, "-")
	s = repeatedSeparators.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-./")
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-./")
	}
	if s == "" {
		return "change"
	}
	return s
}

func parseCount(s string) int {
	var count int
	_, _ = fmt.Sscanf(strings.TrimSpace(s), "%d", &count)
	return count
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
