package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"
)

const maxPromptDiff = 250 * 1024

var conventionalSubject = regexp.MustCompile(`^[a-z][a-z0-9-]*(\([a-z0-9._/-]+\))?!?: .{1,72}$`)
var invalidBranchChars = regexp.MustCompile(`[^a-z0-9_/-]+`)
var repeatedSeparators = regexp.MustCompile(`[-/._]{2,}`)
var invalidScopeChars = regexp.MustCompile(`[^a-z0-9._/-]+`)
var conventionalScope = regexp.MustCompile(`^[a-z0-9._/-]+$`)

// generateLocalCommitMessage creates a conservative Conventional Commit
// subject from changed file paths. It is deterministic and works offline.
func generateLocalCommitMessage(diff string) (string, error) {
	paths := changedPaths(diff)
	if len(paths) == 0 {
		return "", errors.New("could not identify changed files in diff; provide --message")
	}
	kind := classifyChanges(paths)
	scope := commonScope(paths)
	subject := "update " + describePaths(paths)
	if scope != "" {
		subject = kind + "(" + scope + "): " + subject
	} else {
		subject = kind + ": " + subject
	}
	if len([]rune(subject)) > 72 {
		if scope != "" {
			subject = kind + "(" + scope + "): update " + fmt.Sprintf("%d files", len(paths))
		} else {
			subject = kind + ": update " + fmt.Sprintf("%d files", len(paths))
		}
	}
	return subject, nil
}

func changedPaths(records string) []string {
	seen := make(map[string]bool)
	var paths []string
	for _, file := range strings.Split(records, "\x00") {
		if file != "" && !seen[file] {
			seen[file] = true
			paths = append(paths, file)
		}
	}
	return paths
}

func classifyChanges(paths []string) string {
	kind := ""
	for _, file := range paths {
		current := "chore"
		switch {
		case strings.HasPrefix(file, ".github/workflows/"):
			current = "ci"
		case strings.HasPrefix(file, "docs/"), strings.HasSuffix(strings.ToLower(file), ".md"):
			current = "docs"
		case strings.HasSuffix(file, "_test.go"), strings.Contains(file, "/test/"), strings.Contains(file, "/tests/"), strings.HasSuffix(file, ".spec.go"):
			current = "test"
		case file == "go.mod" || file == "go.sum" || path.Base(file) == "Makefile" || path.Base(file) == "Dockerfile":
			current = "build"
		}
		if kind == "" {
			kind = current
		} else if kind != current {
			return "chore"
		}
	}
	if kind == "" {
		return "chore"
	}
	return kind
}

func commonScope(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	dir := path.Dir(paths[0])
	if dir == "." {
		return ""
	}
	for _, file := range paths[1:] {
		if path.Dir(file) != dir {
			return ""
		}
	}
	scope := strings.ToLower(path.Base(dir))
	scope = invalidScopeChars.ReplaceAllString(scope, "-")
	scope = strings.Trim(scope, "-._/")
	if scope == "" || len([]rune(scope)) > 20 || !conventionalScope.MatchString(scope) {
		return ""
	}
	return scope
}

func describePaths(paths []string) string {
	names := make([]string, 0, len(paths))
	for _, file := range paths {
		name := path.Base(file)
		if name != "" && name != "." {
			names = append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return "working tree changes"
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return fmt.Sprintf("%d files", len(names))
	}
}

func generateAICommitMessage(ctx context.Context, diff string) (string, error) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("cannot find the Claude Code CLI; install `claude`, or omit --ai to use local generation")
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
	// Claude får bara läsa diffen från stdin. En tom arbetskatalog och
	// begränsade inställningar hindrar att hooks och MCP-servrar i det granskade
	// repot körs. Utan bilagor expanderas inte heller @sökväg i diffen, vilket
	// annars skickar lokala filer till modellen.
	workDir, err := os.MkdirTemp("", "gh-kamikaze-ai-")
	if err != nil {
		return "", fmt.Errorf("create isolated directory for Claude: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()
	cmd := exec.CommandContext(cmdCtx, claude, "-p", prompt,
		"--tools", "", "--setting-sources", "user", "--strict-mcp-config", "--no-session-persistence")
	cmd.Dir = workDir
	cmd.Env = mergedEnv(map[string]string{"CLAUDE_CODE_DISABLE_ATTACHMENTS": "1"})
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.Stdin = strings.NewReader(diff)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("commit-message generation with Claude failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	message := strings.TrimSpace(stdout.String())
	if message == "" {
		return "", errors.New("got an empty commit message from Claude; retry with --message or omit --ai")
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
