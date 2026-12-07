package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
			return fmt.Errorf("Git operation in progress (%s); finish or abort it before running gh kamikaze", name)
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
	info, err := f.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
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
func mergedEnv(extra map[string]string) []string {
	if len(extra) == 0 {
		return os.Environ()
	}
	values := make(map[string]string)
	for _, entry := range os.Environ() {
		if i := strings.IndexByte(entry, '='); i >= 0 {
			values[entry[:i]] = entry[i+1:]
		}
	}
	for key, value := range extra {
		values[key] = value
	}
	env := make([]string, 0, len(values))
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}
