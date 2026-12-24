package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

func ensureNoOperationInProgress(ctx context.Context, root string) error {
	checks := []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"}
	gitDir, err := gitOutput(ctx, root, nil, "rev-parse", "--git-dir")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(strings.TrimSpace(gitDir)) {
		gitDir = filepath.Join(root, strings.TrimSpace(gitDir))
	}
	for _, name := range checks {
		if _, err := os.Stat(filepath.Join(gitDir, name)); err == nil {
			return fmt.Errorf("a Git operation is in progress (%s); finish or abort it before running gh kamikaze", name)
		}
	}
	return nil
}

func validateBranch(branch string) error {
	if strings.HasPrefix(branch, "-") || strings.HasSuffix(branch, ".") || strings.Contains(branch, "..") || strings.Contains(branch, "@{") || strings.Contains(branch, "//") || strings.Contains(branch, "\\") || strings.ContainsAny(branch, " ~^:?*[\t\n") {
		return fmt.Errorf("invalid Git branch name %q", branch)
	}
	if strings.TrimSpace(branch) != branch || branch == "" {
		return fmt.Errorf("invalid Git branch name %q", branch)
	}
	return nil
}

func isTerminal(f *os.File) bool {
	return f != nil && term.IsTerminal(int(f.Fd()))
}

func gitOutput(ctx context.Context, dir string, env map[string]string, args ...string) (string, error) {
	return runOutput(ctx, dir, env, "git", args...)
}
func gitOutputWithInput(ctx context.Context, dir string, env map[string]string, input string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = mergedEnv(env)
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
func runOutput(ctx context.Context, dir string, env map[string]string, binary string, args ...string) (string, error) {
	cmdArgs := args
	if binary == "git" {
		cmdArgs = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, binary, cmdArgs...)
	cmd.Dir = dir
	cmd.Env = mergedEnv(env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", binary, strings.Join(args, " "), err, detail)
	}
	return stdout.String(), nil
}

// Variabler som pekar Git mot ett annat repo, index eller objektlager än det som anges
// med -C. Hookar och vissa skal sätter dem.
var repositoryEnv = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_COMMON_DIR": true, "GIT_INDEX_FILE": true,
	"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_NAMESPACE": true,
}

func mergedEnv(extra map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := extra[name]; !replaced && !repositoryEnv[name] {
			env = append(env, entry)
		}
	}
	for key, value := range extra {
		env = append(env, key+"="+value)
	}
	return env
}
