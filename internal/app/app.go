// Package app implements the guarded Git-to-pull-request workflow.
package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Options controls one complete working-tree-to-pull-request run.
type Options struct {
	Profile            string
	All                bool
	ActionLock         bool
	NoActionLock       bool
	NoInteractive      bool
	Quiet              bool
	UseDefault         bool
	skipImporterUpdate bool
	Message            string
	AI                 bool
	Branch             string
	Base               string
	Remote             string
	DryRun             bool
	Yes                bool
	NoAutoMerge        bool
	Draft              bool
	KeepBranch         bool
	Version            bool
}

// App executes the workflow using the current working directory and local CLIs.
type App struct {
	In  io.Reader
	Out io.Writer
}

// New returns an App connected to the process standard streams.
func New() *App { return &App{In: os.Stdin, Out: os.Stdout} }

// Run plans, confirms, and executes a single working-tree-to-PR transaction.
func (a *App) Run(ctx context.Context, opts Options) error {
	if opts.Quiet {
		a.Out = io.Discard
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	if opts.Profile == "" {
		opts.Profile = "default"
	}
	if opts.All {
		return a.RunAll(ctx, opts)
	}
	return a.runAt(ctx, opts, cwd)
}

func (a *App) runAt(ctx context.Context, opts Options, cwd string) error {
	root, err := gitOutput(ctx, cwd, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return errors.New("not inside a Git repository")
	}
	root = strings.TrimSpace(root)
	if opts.Draft && !opts.NoAutoMerge {
		return errors.New("--draft cannot be combined with automatic merge; use --draft --no-auto-merge")
	}

	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("GitHub CLI (gh) is required and must be on PATH")
	}
	if _, err := ghOutput(ctx, cwd, "auth", "status"); err != nil {
		return fmt.Errorf("GitHub CLI is not authenticated; run `gh auth login` first: %w", err)
	}
	if _, err := gitOutput(ctx, root, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return errors.New("repository has no commits yet; create the initial commit first")
	}
	if err := ensureNoOperationInProgress(ctx, root); err != nil {
		return err
	}
	unmerged, err := gitOutput(ctx, root, nil, "ls-files", "-u")
	if err != nil {
		return fmt.Errorf("check for unresolved index entries: %w", err)
	}
	if strings.TrimSpace(unmerged) != "" {
		return errors.New("the index contains unresolved merge conflicts; resolve them before running gh kamikaze")
	}
	branchNow, err := gitOutput(ctx, root, nil, "branch", "--show-current")
	if err != nil || strings.TrimSpace(branchNow) == "" {
		return errors.New("cannot determine the current branch (detached HEAD is not supported)")
	}
	branchNow = strings.TrimSpace(branchNow)
	if opts.Remote == "" {
		opts.Remote = "origin"
	}
	if opts.Profile == "" {
		opts.Profile = "default"
	}
	remoteNames, err := gitOutput(ctx, root, nil, "remote")
	if err != nil {
		return fmt.Errorf("list Git remotes: %w", err)
	}
	remoteFound := false
	for _, name := range strings.Split(strings.TrimSpace(remoteNames), "\n") {
		if name == opts.Remote {
			remoteFound = true
			break
		}
	}
	if !remoteFound {
		return fmt.Errorf("remote %q is unavailable; choose one of: %s", opts.Remote, strings.ReplaceAll(strings.TrimSpace(remoteNames), "\n", ", "))
	}
	if _, err := gitOutput(ctx, root, nil, "remote", "get-url", opts.Remote); err != nil {
		return fmt.Errorf("remote %q has no usable URL: %w", opts.Remote, err)
	}
	base := strings.TrimSpace(opts.Base)
	if base == "" {
		base, err = detectBase(ctx, root, opts.Remote)
		if err != nil {
			return err
		}
	}
	if base == "" {
		return errors.New("could not determine the PR base branch; pass --base")
	}
	if _, err := gitOutput(ctx, root, nil, "check-ref-format", "--branch", base); err != nil {
		return fmt.Errorf("invalid PR base branch %q: %w", base, err)
	}
	baseRef := "refs/heads/" + base
	baseCheck := exec.CommandContext(ctx, "git", "-C", root, "ls-remote", "--heads", opts.Remote, baseRef)
	baseOut, baseErr := baseCheck.CombinedOutput()
	if baseErr != nil {
		return fmt.Errorf("check PR base branch %q on remote %q: %w: %s", base, opts.Remote, baseErr, strings.TrimSpace(string(baseOut)))
	}
	remoteBaseFields := strings.Fields(string(baseOut))
	if len(remoteBaseFields) == 0 {
		return fmt.Errorf("PR base branch %q does not exist on remote %q", base, opts.Remote)
	}
	localCommitsAhead := 0
	if opts.Base == "" {
		trackingBase := "refs/remotes/" + opts.Remote + "/" + base
		localBaseSHA, refErr := gitOutput(ctx, root, nil, "rev-parse", "--verify", trackingBase)
		if refErr != nil {
			return fmt.Errorf("remote-tracking branch %s/%s is missing; run `git fetch %s %s` before gh kamikaze", opts.Remote, base, opts.Remote, base)
		}
		if strings.TrimSpace(localBaseSHA) != remoteBaseFields[0] {
			return fmt.Errorf("remote-tracking branch %s/%s is stale; run `git fetch %s %s` before gh kamikaze", opts.Remote, base, opts.Remote, base)
		}
		ahead, countErr := gitOutput(ctx, root, nil, "rev-list", "--count", trackingBase+"..HEAD")
		if countErr != nil {
			return fmt.Errorf("compare current branch with default branch: %w", countErr)
		}
		localCommitsAhead = parseCount(ahead)
		behind := 0
		if branchNow == base {
			behindOut, behindErr := gitOutput(ctx, root, nil, "rev-list", "--count", "HEAD.."+trackingBase)
			if behindErr != nil {
				return fmt.Errorf("compare local default branch with remote: %w", behindErr)
			}
			behind = parseCount(behindOut)
		}
		if behind > 0 {
			return fmt.Errorf("local base branch %q is %d commit(s) behind %s; update it with `git pull --ff-only` first", base, behind, opts.Remote)
		}
		if branchNow != base && localCommitsAhead > 0 {
			return fmt.Errorf("current branch %q contains %d commit(s) not in default branch %q; run from %q or explicitly pass --base to confirm an intentional stacked PR", branchNow, localCommitsAhead, base, base)
		}
	}

	if opts.ActionLock && !opts.skipImporterUpdate && !opts.DryRun {
		if _, err := ghOutput(ctx, root, "actions-importer", "update"); err != nil {
			return fmt.Errorf("update Actions Importer extension: %w", err)
		}
		fmt.Fprintln(a.Out, "✓ Actions Importer extension updated")
	}

	// Build a temporary index from HEAD so --dry-run and commit-message generation
	// include staged, unstaged, and untracked files without touching the user's index.
	tmpIndex, err := os.CreateTemp("", "gh-kamikaze-index-*")
	if err != nil {
		return fmt.Errorf("create temporary index: %w", err)
	}
	indexPath := tmpIndex.Name()
	_ = tmpIndex.Close()
	_ = os.Remove(indexPath)
	defer os.Remove(indexPath)
	indexEnv := map[string]string{"GIT_INDEX_FILE": indexPath}
	if _, err := gitOutput(ctx, root, indexEnv, "read-tree", "HEAD"); err != nil {
		return fmt.Errorf("prepare temporary index: %w", err)
	}
	if _, err := gitOutput(ctx, root, indexEnv, "add", "-A"); err != nil {
		return fmt.Errorf("stage snapshot: %w", err)
	}
	diff, err := gitOutput(ctx, root, indexEnv, "diff", gitDiffCached, gitDiffNoExtDiff, "--no-color", gitDiffUnified3)
	if err != nil {
		return fmt.Errorf("read changes: %w", err)
	}
	reviewedTree, err := gitOutput(ctx, root, indexEnv, "write-tree")
	if err != nil {
		return fmt.Errorf("record reviewed snapshot: %w", err)
	}
	changedPathRecords, err := gitOutput(ctx, root, indexEnv, "diff", gitDiffCached, gitDiffNameOnly, "-z")
	if err != nil {
		return fmt.Errorf("read changed file paths: %w", err)
	}
	runActionsLock := opts.ActionLock
	if strings.TrimSpace(diff) == "" && !runActionsLock {
		if opts.DryRun && opts.ActionLock {
			fmt.Fprintln(a.Out, "Dry run — no repository changes made")
			fmt.Fprintf(a.Out, "Profile: %s\n", opts.Profile)
			fmt.Fprintln(a.Out, "Actions Importer: update once for this invocation")
			fmt.Fprintln(a.Out, "Actions Lock: run gh actions-lock (creates or updates the lockfile only when needed)")
			fmt.Fprintln(a.Out, "No repository changes; no branch, commit, or PR would be created.")
			return nil
		}
		return ErrNoChanges
	}
	if len(diff) > maxPromptDiff && opts.Message == "" && opts.AI {
		return fmt.Errorf("diff is %d bytes; refusing to send a very large change set for commit-message generation. Use --message", len(diff))
	}

	message := strings.TrimSpace(opts.Message)
	if message == "" && strings.TrimSpace(diff) == "" && runActionsLock {
		message = "chore(actions): refresh workflow dependency lock"
	}
	if message == "" {
		if opts.AI {
			message, err = generateAICommitMessage(ctx, diff)
		} else {
			message, err = generateLocalCommitMessage(changedPathRecords)
		}
		if err != nil {
			return err
		}
	}
	message, err = validateCommitMessage(message)
	if err != nil {
		return err
	}

	branch := strings.TrimSpace(opts.Branch)
	if branch == "" {
		branch = "kamikaze/" + slugFromSubject(firstLine(message))
	}
	if err := validateBranch(branch); err != nil {
		return err
	}
	if _, err := gitOutput(ctx, root, nil, "check-ref-format", "--branch", branch); err != nil {
		return fmt.Errorf("invalid Git branch name %q: %w", branch, err)
	}
	if branch == branchNow {
		return errors.New("target branch is already checked out; choose a different --branch")
	}
	cmdBranch := exec.CommandContext(ctx, "git", "-C", root, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err := cmdBranch.Run(); err == nil {
		return fmt.Errorf("local branch %q already exists; choose --branch explicitly", branch)
	}
	remoteRef := "refs/heads/" + branch
	ls := exec.CommandContext(ctx, "git", "-C", root, "ls-remote", "--heads", opts.Remote, remoteRef)
	remoteOut, remoteErr := ls.CombinedOutput()
	if remoteErr != nil {
		return fmt.Errorf("check remote branch %q: %w: %s", branch, remoteErr, strings.TrimSpace(string(remoteOut)))
	}
	if len(bytes.TrimSpace(remoteOut)) > 0 {
		return fmt.Errorf("remote branch %q already exists; choose --branch explicitly", branch)
	}

	if opts.DryRun {
		fmt.Fprintf(a.Out, "Dry run — no repository changes made\n\nProfile: %s\nBase:   %s\nRemote: %s\nBranch: %s\n", opts.Profile, base, opts.Remote, branch)
		if opts.ActionLock {
			fmt.Fprintln(a.Out, "Actions Importer: update once for this invocation")
			fmt.Fprintln(a.Out, "Actions Lock: run gh actions-lock (creates or updates the lockfile only when needed)")
		}
		fmt.Fprintf(a.Out, "\nCommit:\n%s\n\nChanges:\n", message)
		stat, _ := gitOutput(ctx, root, indexEnv, "diff", gitDiffCached, "--stat")
		fmt.Fprintln(a.Out, stat)
		if !opts.NoAutoMerge {
			fmt.Fprintln(a.Out, "PR: create with --fill-verbose; enable squash auto-merge")
		} else {
			fmt.Fprintln(a.Out, "PR: create with --fill-verbose; leave open")
		}
		return nil
	}

	fmt.Fprintf(a.Out, "Repository: %s\nProfile:    %s\nBase:       %s\nBranch:     %s\nRemote:     %s\n", root, opts.Profile, base, branch, opts.Remote)
	if localCommitsAhead > 0 {
		fmt.Fprintf(a.Out, "Existing commits included: %d\n", localCommitsAhead)
	}
	fmt.Fprintf(a.Out, "\nCommit:\n%s\n\n", message)
	if !opts.Yes {
		if opts.NoInteractive || !isTerminal(os.Stdin) {
			return errors.New("confirmation required in non-interactive mode; review with --dry-run, then rerun with --yes")
		}
		fmt.Fprint(a.Out, "Proceed with commit, push, PR creation and auto-merge setup? [y/N] ")
		line, readErr := bufio.NewReader(a.In).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("read confirmation: %w", readErr)
		}
		if !strings.EqualFold(strings.TrimSpace(line), "y") && !strings.EqualFold(strings.TrimSpace(line), "yes") {
			return errors.New("cancelled; no repository changes made")
		}
	}

	// From here on each successful side effect is reported. Existing work is never
	// reset or discarded; failures leave the current state recoverable.
	if _, err := gitOutput(ctx, root, nil, "switch", "-c", branch); err != nil {
		return fmt.Errorf("create branch (your changes remain on %s): %w", branchNow, err)
	}
	if runActionsLock {
		if _, err := ghOutput(ctx, root, "actions-lock"); err != nil {
			return fmt.Errorf("Actions Lock failed on %s; branch and working tree are preserved: %w", branch, err)
		}
		fmt.Fprintln(a.Out, "✓ Actions Lock completed")
		// Rebuild the temporary snapshot after maintenance so generated lockfile
		// changes are included in the reviewed commit.
		if _, err := gitOutput(ctx, root, indexEnv, "read-tree", "HEAD"); err != nil {
			return fmt.Errorf("refresh temporary index after Actions Lock: %w", err)
		}
		if _, err := gitOutput(ctx, root, indexEnv, "add", "-A"); err != nil {
			return fmt.Errorf("stage maintenance snapshot: %w", err)
		}
		if _, err := ghOutput(ctx, root, "actions-lock", "--verify"); err != nil {
			return fmt.Errorf("verify Actions Lock maintenance output: %w", err)
		}
		maintenanceTree, err := gitOutput(ctx, root, indexEnv, "write-tree")
		if err != nil {
			return fmt.Errorf("record Actions Lock snapshot: %w", err)
		}
		if err := verifyMaintenanceSnapshot(ctx, root, reviewedTree, maintenanceTree); err != nil {
			return fmt.Errorf("verify reviewed files after Actions Lock: %w; no commit was made. Review the current changes and rerun", err)
		}
		diff, err = gitOutput(ctx, root, indexEnv, "diff", gitDiffCached, gitDiffNoExtDiff, "--no-color", gitDiffUnified3)
		if err != nil {
			return fmt.Errorf("read maintenance changes: %w", err)
		}
		changedPathRecords, err = gitOutput(ctx, root, indexEnv, "diff", gitDiffCached, gitDiffNameOnly, "-z")
		if err != nil {
			return fmt.Errorf("read maintenance file paths: %w", err)
		}
		if strings.TrimSpace(diff) == "" {
			if _, switchErr := gitOutput(ctx, root, nil, "switch", branchNow); switchErr != nil {
				return fmt.Errorf("maintenance produced no changes, and switching back to %s failed; temporary branch %s remains: %w", branchNow, branch, switchErr)
			}
			if _, deleteErr := gitOutput(ctx, root, nil, "branch", "-D", branch); deleteErr != nil {
				return fmt.Errorf("maintenance produced no changes; switched back to %s but could not remove temporary branch %s: %w", branchNow, branch, deleteErr)
			}
			return ErrNoChanges
		}
		if strings.TrimSpace(opts.Message) == "" {
			if opts.AI && len(diff) > maxPromptDiff {
				return fmt.Errorf("maintenance diff is %d bytes; refusing to send a very large change set for commit-message generation. Use --message", len(diff))
			}
			if opts.AI {
				message, err = generateAICommitMessage(ctx, diff)
			} else {
				message, err = generateLocalCommitMessage(changedPathRecords)
			}
			if err != nil {
				return err
			}
			message, err = validateCommitMessage(message)
			if err != nil {
				return err
			}
		}
	}
	if _, err := gitOutput(ctx, root, nil, "add", "-A"); err != nil {
		return fmt.Errorf("stage changes on %s: %w", branch, err)
	}
	actualDiff, err := gitOutput(ctx, root, nil, "diff", gitDiffCached, gitDiffNoExtDiff, "--no-color", gitDiffUnified3)
	if err != nil {
		return fmt.Errorf("verify staged snapshot on %s: %w", branch, err)
	}
	if actualDiff != diff {
		return fmt.Errorf("working tree changed after the plan was generated; changes are preserved on %s but no commit was made. Review and rerun", branch)
	}
	if _, err := gitOutputWithInput(ctx, root, nil, message+"\n", "commit", "-F", "-"); err != nil {
		return fmt.Errorf("commit failed on %s (changes remain in the working tree/index): %w", branch, err)
	}
	fmt.Fprintf(a.Out, "✓ Committed on %s\n", branch)

	if _, err := gitOutput(ctx, root, nil, "push", "-u", opts.Remote, branch); err != nil {
		return fmt.Errorf("push failed; local commit is preserved on %s: %w", branch, err)
	}
	fmt.Fprintf(a.Out, "✓ Pushed %s/%s\n", opts.Remote, branch)

	prArgs := []string{"pr", "create", "--fill-verbose", "--base", base}
	if opts.Draft {
		prArgs = append(prArgs, "--draft")
	}
	prURL, err := ghOutput(ctx, root, prArgs...)
	if err != nil {
		return fmt.Errorf("PR creation failed; branch %s is pushed and ready to retry: %w", branch, err)
	}
	prURL = findURL(prURL)
	if prURL == "" {
		return fmt.Errorf("PR creation returned no URL; branch %s is pushed; inspect with gh pr status", branch)
	}
	fmt.Fprintf(a.Out, "✓ Pull request: %s\n", prURL)

	if opts.NoAutoMerge {
		fmt.Fprintln(a.Out, "Auto-merge not requested; pull request left open.")
		return nil
	}
	mergeArgs := []string{"pr", "merge", prURL, "--squash", "--auto"}
	if !opts.KeepBranch {
		mergeArgs = append(mergeArgs, "--delete-branch")
	}
	if _, err := ghOutput(ctx, root, mergeArgs...); err != nil {
		return fmt.Errorf("PR exists (%s), but enabling squash auto-merge failed: %w", prURL, err)
	}
	fmt.Fprintf(a.Out, "✓ Squash auto-merge enabled. GitHub will merge when required checks and reviews pass.\n%s\n", prURL)
	return nil
}

const (
	gitDiffCached    = "--cached"
	gitDiffNoExtDiff = "--no-ext-diff"
	gitDiffUnified3  = "--unified=3"
	gitDiffNameOnly  = "--name-only"
)

// verifyMaintenanceSnapshot permits Actions Lock to update its lockfile and
// workflow dependency references, but rejects unrelated concurrent edits.
func verifyMaintenanceSnapshot(ctx context.Context, root, reviewedTree, maintenanceTree string) error {
	reviewedTree = strings.TrimSpace(reviewedTree)
	maintenanceTree = strings.TrimSpace(maintenanceTree)
	changed, err := gitOutput(ctx, root, nil, "diff", gitDiffNameOnly, "-z", reviewedTree, maintenanceTree)
	if err != nil {
		return fmt.Errorf("compare reviewed and maintenance trees: %w", err)
	}
	for _, path := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
		if err := verifyMaintenancePath(ctx, root, reviewedTree, maintenanceTree, path); err != nil {
			return err
		}
	}
	return nil
}

func verifyMaintenancePath(ctx context.Context, root, reviewedTree, maintenanceTree, path string) error {
	if path == "" || path == ".github/workflows/actions.lock" {
		return nil
	}
	if !strings.HasPrefix(path, ".github/workflows/") ||
		(!strings.HasSuffix(path, ".yml") && !strings.HasSuffix(path, ".yaml")) {
		return fmt.Errorf("file %s changed outside Actions Lock outputs", path)
	}
	reviewed, err := gitOutput(ctx, root, nil, "show", reviewedTree+":"+path)
	if err != nil {
		return fmt.Errorf("read reviewed workflow %s: %w", path, err)
	}
	maintenance, err := gitOutput(ctx, root, nil, "show", maintenanceTree+":"+path)
	if err != nil {
		return fmt.Errorf("read maintained workflow %s: %w", path, err)
	}
	if normalizeWorkflowUses(reviewed) != normalizeWorkflowUses(maintenance) {
		return fmt.Errorf("workflow %s changed outside dependency references", path)
	}
	return nil
}

func normalizeWorkflowUses(contents string) string {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &document); err != nil || len(document.Content) == 0 {
		return contents
	}
	jobs := yamlMappingValue(document.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return contents
	}
	lines := strings.Split(contents, "\n")
	for i := 1; i < len(jobs.Content); i += 2 {
		job := jobs.Content[i]
		if job.Kind != yaml.MappingNode {
			continue
		}
		normalizeWorkflowUseNode(lines, yamlMappingValue(job, "uses"))
		steps := yamlMappingValue(job, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			if step.Kind == yaml.MappingNode {
				normalizeWorkflowUseNode(lines, yamlMappingValue(step, "uses"))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func yamlMappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func normalizeWorkflowUseNode(lines []string, node *yaml.Node) {
	if node == nil || node.Kind != yaml.ScalarNode || !strings.Contains(node.Value, "@") || node.Line < 1 || node.Line > len(lines) {
		return
	}
	lineIndex := node.Line - 1
	line := lines[lineIndex]
	start := node.Column - 1
	end := yamlScalarEnd(line, start)
	if start < 0 || end <= start || end > len(line) {
		return
	}
	raw := line[start:end]
	value := raw
	quote := byte(0)
	if len(raw) >= 2 && (raw[0] == '"' || raw[0] == '\'') && raw[len(raw)-1] == raw[0] {
		quote = raw[0]
		value = raw[1 : len(raw)-1]
	}
	at := strings.LastIndex(value, "@")
	if at < 0 {
		return
	}
	normalized := value[:at+1] + "<ACTION_VERSION>"
	if quote != 0 {
		normalized = string(quote) + normalized + string(quote)
	}
	lines[lineIndex] = line[:start] + normalized + line[end:]
}

func yamlScalarEnd(line string, start int) int {
	if start >= len(line) {
		return start
	}
	if line[start] == '"' || line[start] == '\'' {
		quote := line[start]
		for i := start + 1; i < len(line); i++ {
			if line[i] == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if line[i] == quote {
				return i + 1
			}
		}
		return len(line)
	}
	for i := start; i < len(line); i++ {
		if line[i] == ' ' || line[i] == '\t' || line[i] == '#' {
			return i
		}
	}
	return len(line)
}

// RunAll processes local repositories sequentially beneath ~/github. It never
// clones repositories and continues after per-repository failures so independent
// work can complete. The discovery root is intentionally fixed.
func (a *App) RunAll(ctx context.Context, opts Options) error {
	home, err := currentUserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	root, err := filepath.Abs(filepath.Join(home, "github"))
	if err != nil {
		return fmt.Errorf("resolve repository root: %w", err)
	}
	repositories, err := discoverRepositories(root)
	if err != nil {
		return err
	}
	if len(repositories) == 0 {
		return fmt.Errorf("no local Git repositories found beneath %s", root)
	}
	if opts.ActionLock && !opts.DryRun {
		if err := prepareBatchActionLock(ctx, repositories[0], a.Out); err != nil {
			return err
		}
		opts.skipImporterUpdate = true
	}
	return a.runRepositories(ctx, opts, repositories)
}

func discoverRepositories(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("repository root %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("repository root %q is not a directory", root)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return []string{root}, nil
	}
	var repositories []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		if entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if _, statErr := os.Stat(filepath.Join(path, ".git")); statErr == nil {
			repositories = append(repositories, path)
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover local repositories beneath %s: %w", root, err)
	}
	return repositories, nil
}

func prepareBatchActionLock(ctx context.Context, repo string, out io.Writer) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("GitHub CLI (gh) is required and must be on PATH")
	}
	if _, err := ghOutput(ctx, repo, "auth", "status"); err != nil {
		return fmt.Errorf("GitHub CLI is not authenticated; run gh auth login first: %w", err)
	}
	if _, err := ghOutput(ctx, repo, "actions-importer", "update"); err != nil {
		return fmt.Errorf("update Actions Importer extension: %w", err)
	}
	fmt.Fprintln(out, "✓ Actions Importer extension updated once for the batch")
	return nil
}

func (a *App) runRepositories(ctx context.Context, opts Options, repositories []string) error {
	var failed, failureDetails, skipped []string
	for _, repository := range repositories {
		fmt.Fprintf(a.Out, "\n=== %s ===\n", repository)
		if err := a.runAt(ctx, opts, repository); err != nil {
			if errors.Is(err, ErrNoChanges) {
				fmt.Fprintf(a.Out, "↷ %s: skipped (no changes)\n", repository)
				skipped = append(skipped, repository)
				continue
			}
			fmt.Fprintf(a.Out, "✗ %s: %v\n", repository, err)
			failed = append(failed, repository)
			failureDetails = append(failureDetails, fmt.Sprintf("%s: %v", repository, err))
		}
	}
	completed := len(repositories) - len(skipped) - len(failed)
	fmt.Fprintf(a.Out, "\nCompleted: %d; skipped: %d; failed: %d.\n", completed, len(skipped), len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d repositories failed: %s", len(failed), len(repositories), strings.Join(failureDetails, "; "))
	}
	return nil
}

// ErrNoChanges marks a repository that has nothing to commit. Batch runs treat
// this as a skip rather than a failure.
var ErrNoChanges = errors.New("working tree has no changes to commit")
