// Package app implements the guarded Git-to-pull-request workflow.
package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Argument till git för att räkna commits.
const (
	revList   = "rev-list"
	countFlag = "--count"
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
	// Err tar emot varningar även med --quiet; utan värde används stderr.
	Err io.Writer
}

// New returns an App connected to the process standard streams.
func New() *App { return &App{In: os.Stdin, Out: os.Stdout} }

// Run plans, confirms, and executes a single working-tree-to-PR transaction.
func (a *App) Run(ctx context.Context, opts Options) error {
	if opts.Quiet {
		a.Out = io.Discard
	}
	if opts.Profile == "" {
		opts.Profile = "default"
	}
	if opts.All {
		return a.RunAll(ctx, opts)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	return a.runAt(ctx, opts, cwd)
}

type runPlan struct {
	root, branchNow, base, remote                    string
	baseSHA, headSHA                                 string
	branchStartSHA                                   string
	localCommitsAhead                                int
	indexPath                                        string
	indexEnv                                         map[string]string
	diff, reviewedTree, changedPathRecords, fileList string
	message, branch                                  string
	runActionsLock                                   bool
}

func (a *App) runAt(ctx context.Context, opts Options, cwd string) error {
	plan, err := validateRunSetup(ctx, cwd, opts)
	if err != nil {
		return err
	}
	if opts.Profile == "" {
		opts.Profile = "default"
	}
	plan, err = prepareRunPlan(ctx, plan, opts)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(plan.indexPath) }()
	if plan.runActionsLock && !opts.skipImporterUpdate && !opts.DryRun {
		if _, err := ghOutput(ctx, plan.root, "actions-importer", "update"); err != nil {
			return fmt.Errorf("update Actions Importer extension: %w", err)
		}
		_, _ = fmt.Fprintln(a.Out, "\u2713 Actions Importer extension updated")
	}
	if strings.TrimSpace(plan.diff) == "" && !plan.runActionsLock {
		return ErrNoChanges
	}
	if opts.DryRun {
		return a.printRunDryRun(ctx, plan, opts)
	}
	if err := a.confirmRun(plan, opts); err != nil {
		return err
	}
	return a.executeRunPlan(ctx, plan, opts)
}

func validateRunSetup(ctx context.Context, cwd string, opts Options) (runPlan, error) {
	root, err := repositoryRoot(ctx, cwd)
	if err != nil {
		return runPlan{}, err
	}
	if err := validateRunPrerequisites(ctx, cwd, root, opts); err != nil {
		return runPlan{}, err
	}
	branch, err := currentBranch(ctx, root)
	if err != nil {
		return runPlan{}, err
	}
	remote := opts.Remote
	if remote == "" {
		remote = "origin"
	}
	runActionsLock, err := validateRunChanges(ctx, root, opts.ActionLock)
	if err != nil {
		return runPlan{}, err
	}
	base, baseSHA, ahead, err := resolveRunBase(ctx, root, remote, branch, opts.Base)
	if err != nil {
		return runPlan{}, err
	}
	return runPlan{root: root, branchNow: branch, base: base, baseSHA: baseSHA, remote: remote, localCommitsAhead: ahead, runActionsLock: runActionsLock}, nil
}

func repositoryRoot(ctx context.Context, cwd string) (string, error) {
	root, err := gitOutput(ctx, cwd, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", errors.New("not inside a Git repository")
	}
	return strings.TrimSpace(root), nil
}

func validateRunPrerequisites(ctx context.Context, cwd, root string, opts Options) error {
	if opts.Draft && !opts.NoAutoMerge {
		return errors.New("--draft cannot be combined with automatic merge; use --draft --no-auto-merge")
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("GitHub CLI (gh) is required and must be on PATH")
	}
	if _, err := ghOutput(ctx, cwd, "auth", "status"); err != nil {
		return fmt.Errorf("GitHub CLI is not authenticated; run gh auth login first: %w", err)
	}
	if _, err := gitOutput(ctx, root, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return errors.New("repository has no commits yet; create the initial commit first")
	}
	if err := ensureNoOperationInProgress(ctx, root); err != nil {
		return err
	}
	unmerged, err := gitOutput(ctx, root, nil, gitLsFilesCommand, "-u")
	if err != nil {
		return fmt.Errorf("check for unresolved index entries: %w", err)
	}
	if strings.TrimSpace(unmerged) != "" {
		return errors.New("the index contains unresolved merge conflicts; resolve them before running gh kamikaze")
	}
	return nil
}

func currentBranch(ctx context.Context, root string) (string, error) {
	branch, err := gitOutput(ctx, root, nil, "branch", "--show-current")
	if err != nil || strings.TrimSpace(branch) == "" {
		return "", errors.New("cannot determine the current branch (detached HEAD is not supported)")
	}
	return strings.TrimSpace(branch), nil
}

func resolveRunBase(ctx context.Context, root, remote, branchNow, requested string) (string, string, int, error) {
	remotes, err := gitOutput(ctx, root, nil, "remote")
	if err != nil {
		return "", "", 0, fmt.Errorf("list Git remotes: %w", err)
	}
	if !hasRemote(remotes, remote) {
		return "", "", 0, fmt.Errorf("remote %q is unavailable; choose one of: %s", remote, strings.ReplaceAll(strings.TrimSpace(remotes), "\n", ", "))
	}
	if _, err := gitOutput(ctx, root, nil, "remote", "get-url", remote); err != nil {
		return "", "", 0, fmt.Errorf("remote %q has no usable URL: %w", remote, err)
	}
	base := strings.TrimSpace(requested)
	explicitBase := base != ""
	if !explicitBase {
		base, err = detectBase(ctx, root, remote)
		if err != nil {
			return "", "", 0, err
		}
	}
	if base == "" {
		return "", "", 0, errors.New("could not determine the PR base branch; pass --base")
	}
	if _, err := gitOutput(ctx, root, nil, "check-ref-format", "--branch", base); err != nil {
		return "", "", 0, fmt.Errorf("invalid PR base branch %q: %w", base, err)
	}
	sha, err := getRemoteBranchSHA(ctx, root, remote, base)
	if err != nil {
		return "", "", 0, err
	}
	ahead, err := validateTrackingBase(ctx, root, remote, base, branchNow, explicitBase, sha)
	return base, sha, ahead, err
}

func hasRemote(remotes, wanted string) bool {
	for _, remote := range strings.Split(strings.TrimSpace(remotes), "\n") {
		if remote == wanted {
			return true
		}
	}
	return false
}

func getRemoteBranchSHA(ctx context.Context, root, remote, base string) (string, error) {
	out, err := gitOutput(ctx, root, nil, "ls-remote", "--heads", remote, gitHeadsPrefix+base)
	if err != nil {
		return "", fmt.Errorf("check PR base branch %q on remote %q: %w", base, remote, err)
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", fmt.Errorf("PR base branch %q does not exist on remote %q", base, remote)
	}
	return fields[0], nil
}

func validateTrackingBase(ctx context.Context, root, remote, base, branchNow string, explicitBase bool, remoteSHA string) (int, error) {
	if explicitBase {
		aheadText, err := gitOutput(ctx, root, nil, revList, countFlag, remoteSHA+"..HEAD")
		if err != nil {
			return 0, fmt.Errorf("list commits not in %s/%s; run git fetch %s %s first: %w", remote, base, remote, base, err)
		}
		return parseCount(aheadText), nil
	}
	tracking := "refs/remotes/" + remote + "/" + base
	localSHA, err := gitOutput(ctx, root, nil, "rev-parse", "--verify", tracking)
	if err != nil {
		return 0, fmt.Errorf("remote-tracking branch %s/%s is missing; run git fetch %s %s before gh kamikaze", remote, base, remote, base)
	}
	if strings.TrimSpace(localSHA) != remoteSHA {
		return 0, fmt.Errorf("remote-tracking branch %s/%s is stale; run git fetch %s %s before gh kamikaze", remote, base, remote, base)
	}
	aheadText, err := gitOutput(ctx, root, nil, revList, countFlag, tracking+"..HEAD")
	if err != nil {
		return 0, fmt.Errorf("compare current branch with default branch: %w", err)
	}
	ahead := parseCount(aheadText)
	if branchNow == base {
		behindText, err := gitOutput(ctx, root, nil, revList, countFlag, "HEAD.."+tracking)
		if err != nil {
			return 0, fmt.Errorf("compare local default branch with remote: %w", err)
		}
		behind := parseCount(behindText)
		if behind > 0 {
			return 0, fmt.Errorf("local base branch %q is %d commit(s) behind %s; update it with git pull --ff-only first", base, behind, remote)
		}
	}
	if branchNow != base && ahead > 0 {
		return 0, fmt.Errorf("current branch %q contains %d commit(s) not in default branch %q; run from %q or explicitly pass --base to confirm an intentional stacked PR", branchNow, ahead, base, base)
	}
	return ahead, nil
}

func validateRunChanges(ctx context.Context, root string, actionLockRequested bool) (bool, error) {
	runActionsLock := actionLockRequested
	if runActionsLock {
		hasInputs, err := hasActionsLockInputs(root)
		if err != nil {
			return false, fmt.Errorf("inspect Actions Lock inputs: %w", err)
		}
		runActionsLock = hasInputs
	}
	if runActionsLock {
		hasLocalRefs, err := hasLocalActionReferences(ctx, root)
		if err != nil {
			return false, fmt.Errorf("inspect local Actions references: %w", err)
		}
		if hasLocalRefs {
			return false, errors.New("refusing automatic maintenance: Actions Lock would migrate local action references; those edits require a separate review")
		}
		return true, nil
	}
	status, err := gitOutput(ctx, root, nil, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, fmt.Errorf("check working tree changes: %w", err)
	}
	if strings.TrimSpace(status) == "" {
		return false, ErrNoChanges
	}
	return false, nil
}

func hasLocalActionReferences(ctx context.Context, root string) (bool, error) {
	paths, err := gitOutput(ctx, root, nil, gitLsFilesCommand, "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return false, fmt.Errorf("list repository files: %w", err)
	}
	for _, path := range strings.Split(strings.TrimSuffix(paths, "\x00"), "\x00") {
		if path == "" || !isActionsLockYAML(path) {
			continue
		}
		filename, err := repositoryFilePath(root, path)
		if err != nil {
			return false, fmt.Errorf("resolve repository file %q: %w", path, err)
		}
		contents, err := os.ReadFile(filename)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("read %s: %w", path, err)
		}
		var document yaml.Node
		if err := yaml.Unmarshal(contents, &document); err != nil {
			return false, fmt.Errorf("parse %s while checking local action references: %w", path, err)
		}
		if yamlContainsLocalActionReference(&document, root) {
			return true, nil
		}
	}
	return false, nil
}

func repositoryFilePath(root, path string) (string, error) {
	if !filepath.IsLocal(path) {
		return "", errors.New("path is not a local repository path")
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	clean := filepath.Clean(path)
	filename := filepath.Join(absoluteRoot, clean)
	relative, err := filepath.Rel(absoluteRoot, filename)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes the repository root")
	}
	current := absoluteRoot
	for _, component := range strings.Split(clean, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("inspect repository path component: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("path traverses a symbolic link")
		}
	}
	return filename, nil
}

func isActionsLockYAML(path string) bool {
	path = filepath.ToSlash(path)
	if !strings.HasSuffix(path, ".yml") && !strings.HasSuffix(path, ".yaml") {
		return false
	}
	return strings.HasPrefix(path, ".github/workflows/") ||
		filepath.Base(filepath.FromSlash(path)) == "action.yml" ||
		filepath.Base(filepath.FromSlash(path)) == "action.yaml"
}

func yamlContainsLocalActionReference(node *yaml.Node, root string) bool {
	if node == nil {
		return false
	}
	return yamlMappingHasLocalActionReference(node, root) ||
		yamlChildrenContainLocalActionReference(node.Content, root)
}

func yamlMappingHasLocalActionReference(node *yaml.Node, root string) bool {
	if node.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if isLocalActionReference(node.Content[i], node.Content[i+1], root) {
			return true
		}
	}
	return false
}

func isLocalActionReference(key, value *yaml.Node, root string) bool {
	if key.Value != "uses" || value.Kind != yaml.ScalarNode {
		return false
	}
	ref := strings.TrimSpace(value.Value)
	if !strings.HasPrefix(ref, "./") || !filepath.IsLocal(filepath.FromSlash(ref)) {
		return false
	}
	if strings.HasSuffix(strings.ToLower(ref), ".yml") || strings.HasSuffix(strings.ToLower(ref), ".yaml") {
		return false
	}
	target := filepath.Clean(filepath.Join(root, filepath.FromSlash(ref)))
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false
	}
	for _, manifest := range []string{"action.yml", "action.yaml"} {
		info, err := os.Stat(filepath.Join(target, manifest))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func yamlChildrenContainLocalActionReference(children []*yaml.Node, root string) bool {
	for _, child := range children {
		if yamlContainsLocalActionReference(child, root) {
			return true
		}
	}
	return false
}

const (
	githubDirectoryName      = ".github"
	githubWorkflowsDirectory = ".github/workflows"
)

func hasActionsLockInputs(root string) (bool, error) {
	lockfile := filepath.Join(root, githubDirectoryName, "workflows", "actions.lock")
	if _, err := os.Stat(lockfile); err == nil {
		return true, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	workflowDir := filepath.Join(root, githubDirectoryName, "workflows")
	found := false
	err := filepath.WalkDir(workflowDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".yml", ".yaml":
			found = true
			return fs.SkipAll
		default:
			return nil
		}
	})
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return found, nil
}

func prepareRunPlan(ctx context.Context, plan runPlan, opts Options) (runPlan, error) {
	tmp, err := os.CreateTemp("", "gh-kamikaze-index-*")
	if err != nil {
		return runPlan{}, fmt.Errorf("create temporary index: %w", err)
	}
	plan.indexPath = tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(plan.indexPath)
	keepIndex := false
	defer func() {
		if !keepIndex {
			_ = os.Remove(plan.indexPath)
		}
	}()
	plan.indexEnv = map[string]string{"GIT_INDEX_FILE": plan.indexPath}
	if err := buildRunSnapshot(ctx, &plan); err != nil {
		_ = os.Remove(plan.indexPath)
		return runPlan{}, err
	}
	if strings.TrimSpace(plan.diff) == "" && !plan.runActionsLock {
		return plan, nil
	}
	if len(plan.diff) > maxPromptDiff && opts.Message == "" && opts.AI {
		return runPlan{}, fmt.Errorf("diff is %d bytes; refusing to send a very large change set for commit-message generation. Use --message", len(plan.diff))
	}
	plan.message, err = createPlanMessage(ctx, plan.diff, plan.changedPathRecords, opts, plan.runActionsLock)
	if err != nil {
		return runPlan{}, err
	}
	plan.branch, err = validateTargetBranch(ctx, plan.root, plan.branchNow, plan.remote, plan.message, opts.Branch)
	if err != nil {
		return runPlan{}, err
	}
	keepIndex = true
	return plan, nil
}

func buildRunSnapshot(ctx context.Context, plan *runPlan) error {
	head, err := gitOutput(ctx, plan.root, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return fmt.Errorf("read HEAD: %w", err)
	}
	plan.headSHA = strings.TrimSpace(head)
	if err := resetTemporaryIndex(ctx, *plan); err != nil {
		return fmt.Errorf("prepare temporary index: %w", err)
	}
	if _, err := gitOutput(ctx, plan.root, plan.indexEnv, "add", "-A"); err != nil {
		return fmt.Errorf("stage snapshot: %w", err)
	}
	plan.diff, err = gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, gitDiffNoExtDiff, gitDiffNoTextconv, gitNoColor, gitDiffUnified3)
	if err != nil {
		return fmt.Errorf("read changes: %w", err)
	}
	plan.reviewedTree, err = gitOutput(ctx, plan.root, plan.indexEnv, "write-tree")
	if err != nil {
		return fmt.Errorf("record reviewed snapshot: %w", err)
	}
	plan.changedPathRecords, err = gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, gitDiffNameOnly, "-z")
	if err != nil {
		return fmt.Errorf("read changed file paths: %w", err)
	}
	plan.fileList, err = listPublishedFiles(ctx, *plan)
	if err != nil {
		return fmt.Errorf("list changed files: %w", err)
	}
	return nil
}

// resetTemporaryIndex kopierar det riktiga indexet, så att skip-worktree-poster och
// ignorerade filer som tvingats in hanteras som vid själva commiten.
func resetTemporaryIndex(ctx context.Context, plan runPlan) error {
	path, err := gitOutput(ctx, plan.root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return err
	}
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(plan.root, path)
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		_, err = gitOutput(ctx, plan.root, plan.indexEnv, "read-tree", "HEAD")
		return err
	}
	if err != nil {
		return err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(plan.indexPath, content, 0o600); err != nil {
		return err
	}
	// Git jämför filtider med indexets tid för att hitta ändringar; behåll den.
	return os.Chtimes(plan.indexPath, info.ModTime(), info.ModTime())
}

// listPublishedFiles listar det som pushen tar med: ändringarna i arbetsträdet,
// varje fil som berörs av en commit som saknas i basen på fjärren och
// nettoskillnaden mot den gemensamma basen. Den sista fångar en merge som har
// behållit den egna sidan och därmed tar bort eller återställer basens filer.
func listPublishedFiles(ctx context.Context, plan runPlan) (string, error) {
	list, err := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, "--name-status")
	if err != nil || plan.localCommitsAhead == 0 {
		return list, err
	}
	committed, err := gitOutput(ctx, plan.root, nil, "log", "--diff-merges=dense-combined", "--no-show-signature", "--format=", "--name-status", plan.baseSHA+"..HEAD")
	if err != nil {
		return "", err
	}
	mergeBase, err := gitOutput(ctx, plan.root, nil, "merge-base", plan.baseSHA, "HEAD")
	if err != nil {
		return "", err
	}
	net, err := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, "--name-status", strings.TrimSpace(mergeBase))
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	var lines []string
	for _, line := range strings.Split(committed+net+list, "\n") {
		if line != "" && !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func createPlanMessage(ctx context.Context, diff, paths string, opts Options, actionsLock bool) (string, error) {
	message := strings.TrimSpace(opts.Message)
	if message == "" && strings.TrimSpace(diff) == "" && actionsLock {
		message = "chore(actions): refresh workflow dependency lock"
	}
	if message == "" {
		var err error
		if opts.AI {
			message, err = generateAICommitMessage(ctx, diff)
		} else {
			message, err = generateLocalCommitMessage(paths)
		}
		if err != nil {
			return "", err
		}
	}
	return validateCommitMessage(message)
}

func validateTargetBranch(ctx context.Context, root, current, remote, message, requested string) (string, error) {
	branch := strings.TrimSpace(requested)
	if branch == "" {
		branch = "kamikaze/" + slugFromSubject(firstLine(message))
	}
	if err := validateBranch(branch); err != nil {
		return "", err
	}
	if _, err := gitOutput(ctx, root, nil, "check-ref-format", "--branch", branch); err != nil {
		return "", fmt.Errorf("invalid Git branch name %q: %w", branch, err)
	}
	if branch == current {
		return "", errors.New("target branch is already checked out; choose a different --branch")
	}
	if _, err := gitOutput(ctx, root, nil, "show-ref", "--verify", gitQuietFlag, gitHeadsPrefix+branch); err == nil {
		return "", fmt.Errorf("local branch %q already exists; choose --branch explicitly", branch)
	}
	out, err := gitOutput(ctx, root, nil, "ls-remote", "--heads", remote, gitHeadsPrefix+branch)
	if err != nil {
		return "", fmt.Errorf("check remote branch %q: %w", branch, err)
	}
	if strings.TrimSpace(out) != "" {
		return "", fmt.Errorf("remote branch %q already exists; choose --branch explicitly", branch)
	}
	return branch, nil
}

func (a *App) printRunDryRun(ctx context.Context, plan runPlan, opts Options) error {
	_, _ = fmt.Fprintf(a.Out, "Dry run — no repository changes made\n\nProfile: %s\nBase:   %s\nRemote: %s\nBranch: %s\n", opts.Profile, plan.base, plan.remote, plan.branch)
	if plan.runActionsLock {
		_, _ = fmt.Fprintln(a.Out, "Actions Importer: update once for this invocation")
		_, _ = fmt.Fprintln(a.Out, "Actions Lock: run gh actions-lock (creates or updates the lockfile only when needed)")
	}
	_, _ = fmt.Fprintf(a.Out, "\nCommit:\n%s\n\nChanges:\n", plan.message)
	stat, _ := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, "--stat")
	_, _ = fmt.Fprintln(a.Out, stat)
	a.printPublishedFiles(plan)
	if opts.NoAutoMerge {
		_, _ = fmt.Fprintln(a.Out, "PR: create with --fill-verbose; leave open")
	} else {
		_, _ = fmt.Fprintln(a.Out, "PR: create with --fill-verbose; enable squash auto-merge if the base requires checks or reviews")
	}
	return nil
}

func (a *App) printPublishedFiles(plan runPlan) {
	if plan.localCommitsAhead > 0 {
		_, _ = fmt.Fprintf(a.Out, "Existing commits included: %d\n", plan.localCommitsAhead)
	}
	if files := strings.TrimSpace(plan.fileList); files != "" {
		_, _ = fmt.Fprintf(a.Out, "\nFiles (A = new):\n%s\n", files)
	}
}

func (a *App) confirmRun(plan runPlan, opts Options) error {
	_, _ = fmt.Fprintf(a.Out, "Repository: %s\nProfile:    %s\nBase:       %s\nBranch:     %s\nRemote:     %s\n", plan.root, opts.Profile, plan.base, plan.branch, plan.remote)
	a.printPublishedFiles(plan)
	_, _ = fmt.Fprintf(a.Out, "\nCommit:\n%s\n\n", plan.message)
	if opts.Yes {
		return nil
	}
	if opts.NoInteractive || !isTerminal(os.Stdin) {
		return errors.New("confirmation required in non-interactive mode; review with --dry-run, then rerun with --yes")
	}
	_, _ = fmt.Fprint(a.Out, "Proceed with commit, push, PR creation and auto-merge setup? [y/N] ")
	line, err := bufio.NewReader(a.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read confirmation: %w", err)
	}
	if strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes") {
		return nil
	}
	return errors.New("cancelled; no repository changes made")
}

func (a *App) executeRunPlan(ctx context.Context, plan runPlan, opts Options) error {
	branchStartSHA, err := gitOutput(ctx, plan.root, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return fmt.Errorf("record temporary branch start: %w", err)
	}
	plan.branchStartSHA = strings.TrimSpace(branchStartSHA)
	if plan.headSHA != "" && plan.branchStartSHA != plan.headSHA {
		return errors.New("HEAD moved after the plan was generated; no repository changes made. Review and rerun")
	}
	if _, err := gitOutput(ctx, plan.root, nil, "switch", "-c", plan.branch, plan.branchStartSHA); err != nil {
		return fmt.Errorf("create branch (your changes remain on %s): %w", plan.branchNow, err)
	}
	if plan.runActionsLock {
		// Meddelandet i planen har bekräftats och får inte bytas efteråt.
		var err error
		plan.diff, plan.changedPathRecords, err = a.runActionsLockMaintenance(ctx, plan)
		if err != nil {
			return err
		}
		if strings.TrimSpace(plan.diff) == "" {
			return cleanupEmptyMaintenanceBranch(ctx, plan)
		}
	}
	head, err := a.commitReviewedSnapshot(ctx, plan)
	if err != nil {
		return err
	}
	return a.pushAndCreatePullRequest(ctx, plan, opts, head)
}

func (a *App) runActionsLockMaintenance(ctx context.Context, plan runPlan) (string, string, error) {
	if err := runActionsLockTool(ctx, plan, a.Out); err != nil {
		return "", "", err
	}
	lockfile := filepath.Join(".github", "workflows", "actions.lock")
	stagedLockSHA, lockMissing, err := captureStagedLockfile(ctx, plan, lockfile)
	if err != nil {
		return "", "", err
	}
	if err := verifyStagedLockfile(ctx, plan, lockfile, stagedLockSHA, lockMissing); err != nil {
		return "", "", err
	}
	if err := verifyWorkflowFilesUnchanged(ctx, plan); err != nil {
		return "", "", err
	}
	return buildMaintenanceDiff(ctx, plan)
}

func runActionsLockTool(ctx context.Context, plan runPlan, output io.Writer) error {
	if _, err := ghOutput(ctx, plan.root, "actions-lock"); err != nil {
		return fmt.Errorf("the Actions Lock run failed on %s; branch and working tree are preserved: %w", plan.branch, err)
	}
	_, _ = fmt.Fprintln(output, "Actions Lock completed")
	if err := restoreWorkflowUseComments(ctx, plan.root, plan.reviewedTree); err != nil {
		return fmt.Errorf("preserve workflow comments after Actions Lock: %w", err)
	}
	if err := resetTemporaryIndex(ctx, plan); err != nil {
		return fmt.Errorf("refresh temporary index after Actions Lock: %w", err)
	}
	if _, err := gitOutput(ctx, plan.root, plan.indexEnv, "add", "-A"); err != nil {
		return fmt.Errorf("stage maintenance snapshot: %w", err)
	}
	return nil
}

func captureStagedLockfile(ctx context.Context, plan runPlan, lockfile string) (string, bool, error) {
	lockPath := filepath.ToSlash(lockfile)
	stagedLockSHA, err := gitOutput(ctx, plan.root, plan.indexEnv, "rev-parse", ":"+lockPath)
	if err == nil {
		return strings.TrimSpace(stagedLockSHA), false, nil
	}
	if _, statErr := os.Stat(filepath.Join(plan.root, lockfile)); !errors.Is(statErr, os.ErrNotExist) {
		return "", false, fmt.Errorf("read staged Actions Lock file: %w", err)
	}
	stagedEntry, entryErr := gitOutput(ctx, plan.root, plan.indexEnv, gitLsFilesCommand, "--stage", "--", lockPath)
	if entryErr != nil || strings.TrimSpace(stagedEntry) != "" {
		return "", false, fmt.Errorf("the Actions Lock file is absent from the working tree but remains in the staged index: %w", err)
	}
	return "", true, nil
}

func verifyStagedLockfile(ctx context.Context, plan runPlan, lockfile, stagedLockSHA string, lockMissing bool) error {
	if _, err := ghOutput(ctx, plan.root, "actions-lock", "--verify"); err != nil {
		return fmt.Errorf("verify Actions Lock maintenance output: %w", err)
	}
	if lockMissing {
		if _, err := os.Stat(filepath.Join(plan.root, lockfile)); !errors.Is(err, os.ErrNotExist) {
			return errors.New("the Actions Lock file reappeared during verification; no commit was made and the branch was preserved")
		}
		return nil
	}
	verifiedLockSHA, err := gitOutput(ctx, plan.root, nil, "hash-object", lockfile)
	if err != nil {
		return fmt.Errorf("hash verified Actions Lock file: %w", err)
	}
	if strings.TrimSpace(stagedLockSHA) != strings.TrimSpace(verifiedLockSHA) {
		return errors.New("staged Actions Lock file differs from the verified file; no commit was made and the branch was preserved")
	}
	return nil
}

func verifyWorkflowFilesUnchanged(ctx context.Context, plan runPlan) error {
	if _, err := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitQuietFlag, "--", githubWorkflowsDirectory); err != nil {
		return errors.New("workflow files changed during Actions Lock verification; no commit was made and the branch was preserved")
	}
	untrackedWorkflows, err := gitOutput(ctx, plan.root, plan.indexEnv, gitLsFilesCommand, "--others", "--exclude-standard", "--", githubWorkflowsDirectory)
	if err != nil {
		return fmt.Errorf("check untracked workflow files after verification: %w", err)
	}
	if strings.TrimSpace(untrackedWorkflows) != "" {
		return errors.New("workflow files were added during Actions Lock verification; no commit was made and the branch was preserved")
	}
	return nil
}

func buildMaintenanceDiff(ctx context.Context, plan runPlan) (string, string, error) {
	tree, err := gitOutput(ctx, plan.root, plan.indexEnv, "write-tree")
	if err != nil {
		return "", "", fmt.Errorf("record Actions Lock snapshot: %w", err)
	}
	if err := verifyMaintenanceSnapshot(ctx, plan.root, plan.reviewedTree, tree); err != nil {
		return "", "", fmt.Errorf("verify reviewed files after Actions Lock: %w; no commit was made. Review the current changes and rerun", err)
	}
	diff, err := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, gitDiffNoExtDiff, gitDiffNoTextconv, gitNoColor, gitDiffUnified3)
	if err != nil {
		return "", "", fmt.Errorf("read maintenance changes: %w", err)
	}
	paths, err := gitOutput(ctx, plan.root, plan.indexEnv, "diff", gitDiffCached, gitDiffNameOnly, "-z")
	if err != nil {
		return "", "", fmt.Errorf("read maintenance file paths: %w", err)
	}
	return diff, paths, nil
}

func cleanupEmptyMaintenanceBranch(ctx context.Context, plan runPlan) error {
	if _, err := gitOutput(ctx, plan.root, nil, "switch", plan.branchNow); err != nil {
		return fmt.Errorf("maintenance produced no changes, and switching back to %s failed; temporary branch %s remains: %w", plan.branchNow, plan.branch, err)
	}
	if plan.branchStartSHA == "" {
		return fmt.Errorf("maintenance produced no changes; switched back to %s but the temporary branch start SHA is unavailable, so %s was preserved", plan.branchNow, plan.branch)
	}
	ref := gitHeadsPrefix + plan.branch
	currentSHA, err := gitOutput(ctx, plan.root, nil, "rev-parse", "--verify", ref)
	if err != nil {
		return fmt.Errorf("maintenance produced no changes; switched back to %s but temporary branch %s could not be verified and was preserved: %w", plan.branchNow, plan.branch, err)
	}
	if strings.TrimSpace(currentSHA) != plan.branchStartSHA {
		return fmt.Errorf("maintenance produced no changes; switched back to %s but temporary branch %s moved after creation and was preserved", plan.branchNow, plan.branch)
	}
	if _, err := gitOutput(ctx, plan.root, nil, "merge-base", "--is-ancestor", plan.branchStartSHA, plan.branchNow); err != nil {
		return fmt.Errorf("maintenance produced no changes; temporary branch %s is not safely merged into %s and was preserved", plan.branch, plan.branchNow)
	}
	checkedOut, err := branchCheckedOutInWorktree(ctx, plan.root, ref)
	if err != nil {
		return fmt.Errorf("maintenance produced no changes; could not verify whether %s is checked out in another worktree, so it was preserved: %w", plan.branch, err)
	}
	if checkedOut {
		return fmt.Errorf("maintenance produced no changes; temporary branch %s is checked out in another worktree and was preserved", plan.branch)
	}
	if _, err := gitOutput(ctx, plan.root, nil, "update-ref", "-d", ref, plan.branchStartSHA); err != nil {
		return fmt.Errorf("maintenance produced no changes; temporary branch %s changed before deletion and was preserved: %w", plan.branch, err)
	}
	checkedOut, err = branchCheckedOutInWorktree(ctx, plan.root, ref)
	if err != nil {
		return fmt.Errorf("maintenance produced no changes; branch %s was deleted but worktree state could not be rechecked: %w", plan.branch, err)
	}
	if checkedOut {
		if _, err := gitOutput(ctx, plan.root, nil, "show-ref", "--verify", gitQuietFlag, ref); err != nil {
			if restoreErr := restoreBranchRefIfAbsent(ctx, plan.root, ref, plan.branchStartSHA); restoreErr != nil {
				return fmt.Errorf("maintenance produced no changes; branch %s was checked out concurrently and could not be restored without replacing another ref: %w", plan.branch, restoreErr)
			}
		}
		return fmt.Errorf("maintenance produced no changes; temporary branch %s became checked out in another worktree and was preserved", plan.branch)
	}
	return ErrNoChanges
}

func restoreBranchRefIfAbsent(ctx context.Context, root, ref, sha string) error {
	_, err := gitOutput(ctx, root, nil, "update-ref", ref, sha, "")
	return err
}

func branchCheckedOutInWorktree(ctx context.Context, root, ref string) (bool, error) {
	worktrees, err := gitOutput(ctx, root, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("list Git worktrees: %w", err)
	}
	needle := "branch " + ref
	for _, line := range strings.Split(worktrees, "\n") {
		if strings.TrimSpace(line) == needle {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) commitReviewedSnapshot(ctx context.Context, plan runPlan) (string, error) {
	if _, err := gitOutput(ctx, plan.root, nil, "add", "-A"); err != nil {
		return "", fmt.Errorf("stage changes on %s: %w", plan.branch, err)
	}
	actual, err := gitOutput(ctx, plan.root, nil, "diff", gitDiffCached, gitDiffNoExtDiff, gitDiffNoTextconv, gitNoColor, gitDiffUnified3)
	if err != nil {
		return "", fmt.Errorf("verify staged snapshot on %s: %w", plan.branch, err)
	}
	if actual != plan.diff {
		return "", fmt.Errorf("working tree changed after the plan was generated; changes are preserved on %s but no commit was made. Review and rerun", plan.branch)
	}
	reviewed, err := gitOutput(ctx, plan.root, nil, "write-tree")
	if err != nil {
		return "", fmt.Errorf("record staged snapshot on %s: %w", plan.branch, err)
	}
	if _, err := gitOutputWithInput(ctx, plan.root, nil, plan.message+"\n", "commit", "-F", "-"); err != nil {
		return "", fmt.Errorf("commit failed on %s (changes remain in the working tree/index): %w", plan.branch, err)
	}
	// Commit-hookar kan lägga till egna filer eller commits; inget av det har granskats.
	commit, err := gitOutput(ctx, plan.root, nil, "rev-parse", "HEAD", "HEAD^{tree}", "HEAD^")
	if err != nil {
		return "", fmt.Errorf("inspect the new commit on %s: %w", plan.branch, err)
	}
	fields := strings.Fields(commit)
	if len(fields) != 3 || fields[1] != strings.TrimSpace(reviewed) || fields[2] != plan.branchStartSHA {
		return "", fmt.Errorf("a commit hook changed what was committed; nothing was pushed. To review and rerun: git reset --soft %s && git switch %s && git branch -d %s", plan.branchStartSHA, shellQuote(plan.branchNow), shellQuote(plan.branch))
	}
	_, _ = fmt.Fprintf(a.Out, "✓ Committed on %s\n", plan.branch)
	return fields[0], nil
}

// shellQuote gör ett värde säkert att klistra in i ett POSIX-skal. Git tillåter
// bland annat ; och $ i grennamn.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func (a *App) pushAndCreatePullRequest(ctx context.Context, plan runPlan, opts Options, head string) error {
	// Pusha den kontrollerade commiten, inte grennamnet: grenen kan ha fått nya
	// commits efter kontrollen. git push -u sätter ingen upstream för en SHA.
	ref := gitHeadsPrefix + plan.branch
	if _, err := gitOutput(ctx, plan.root, nil, "push", plan.remote, head+":"+ref); err != nil {
		return fmt.Errorf("push failed; local commit is preserved on %s: %w", plan.branch, err)
	}
	for _, setting := range [][2]string{{"remote", plan.remote}, {"merge", ref}} {
		if _, err := gitOutput(ctx, plan.root, nil, "config", "branch."+plan.branch+"."+setting[0], setting[1]); err != nil {
			return fmt.Errorf("branch %s is pushed, but setting its upstream failed: %w", plan.branch, err)
		}
	}
	_, _ = fmt.Fprintf(a.Out, "✓ Pushed %s/%s\n", plan.remote, plan.branch)
	args := []string{"pr", "create", "--fill-verbose", "--base", plan.base}
	if opts.Draft {
		args = append(args, "--draft")
	}
	output, err := ghOutput(ctx, plan.root, args...)
	if err != nil {
		return fmt.Errorf("PR creation failed; branch %s is pushed and ready to retry: %w", plan.branch, err)
	}
	url := findURL(output)
	if url == "" {
		return fmt.Errorf("PR creation returned no URL; branch %s is pushed; inspect with gh pr status", plan.branch)
	}
	_, _ = fmt.Fprintf(a.Out, "✓ Pull request: %s\n", url)
	return a.configurePullRequestMerge(ctx, plan.root, plan.base, head, url, opts)
}

func (a *App) configurePullRequestMerge(ctx context.Context, root, base, head, url string, opts Options) error {
	if opts.NoAutoMerge {
		_, _ = fmt.Fprintln(a.Out, "Auto-merge not requested; pull request left open.")
		return nil
	}
	// gh mergar direkt när inget krävs, även med --auto.
	if required, err := baseRequiresChecksOrReview(ctx, root, url, base); !required {
		reason := fmt.Sprintf("%s has no required status checks or reviews", base)
		if err != nil {
			reason = fmt.Sprintf("could not read the protection of %s (%v)", base, err)
		}
		warnings := a.Err
		if warnings == nil {
			warnings = os.Stderr
		}
		_, _ = fmt.Fprintf(warnings, "Auto-merge not enabled: %s. Pull request left open.\n%s\n", reason, url)
		return nil
	}
	args := []string{"pr", "merge", url, "--squash", "--auto"}
	if !opts.KeepBranch {
		args = append(args, "--delete-branch")
	}
	args = append(args, "--match-head-commit", head)
	if _, err := ghOutput(ctx, root, args...); err != nil {
		return fmt.Errorf("PR exists (%s), but enabling squash auto-merge failed: %w", url, err)
	}
	_, _ = fmt.Fprintf(a.Out, "✓ Squash auto-merge enabled. GitHub will merge when required checks and reviews pass.\n%s\n", url)
	return nil
}

const (
	gitLsFilesCommand = "ls-files"
	gitQuietFlag      = "--quiet"
	gitDiffCached     = "--cached"
	gitDiffNoExtDiff  = "--no-ext-diff"
	gitDiffNoTextconv = "--no-textconv"
	gitDiffUnified3   = "--unified=3"
	gitDiffNameOnly   = "--name-only"
	gitNoColor        = "--no-color"
	gitHeadsPrefix    = "refs/heads/"
)

// verifyMaintenanceSnapshot permits Actions Lock to update its lockfile and
// workflow dependency references, but rejects unrelated concurrent edits.
func verifyMaintenanceSnapshot(ctx context.Context, root, reviewedTree, maintenanceTree string) error {
	reviewedTree = strings.TrimSpace(reviewedTree)
	maintenanceTree = strings.TrimSpace(maintenanceTree)
	changed, err := gitOutput(ctx, root, nil, "diff", "--no-renames", gitDiffNameOnly, "-z", reviewedTree, maintenanceTree)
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
	reviewedMode, reviewedType, err := readGitTreeEntry(ctx, root, reviewedTree, path)
	if err != nil {
		return fmt.Errorf("read reviewed workflow metadata for %s: %w", path, err)
	}
	maintenanceMode, maintenanceType, err := readGitTreeEntry(ctx, root, maintenanceTree, path)
	if err != nil {
		return fmt.Errorf("read maintained workflow metadata for %s: %w", path, err)
	}
	if reviewedMode != maintenanceMode || reviewedType != maintenanceType {
		return fmt.Errorf("workflow %s changed file mode or object type (reviewed %s %s, maintained %s %s)", path, reviewedMode, reviewedType, maintenanceMode, maintenanceType)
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

func restoreWorkflowUseComments(ctx context.Context, root, reviewedTree string) error {
	reviewedTree = strings.TrimSpace(reviewedTree)
	paths, err := gitOutput(ctx, root, nil, "ls-tree", "-r", "--name-only", "-z", reviewedTree, "--", githubWorkflowsDirectory)
	if err != nil {
		return fmt.Errorf("list workflow files: %w", err)
	}
	for _, path := range strings.Split(strings.TrimSuffix(paths, "\x00"), "\x00") {
		if !strings.HasSuffix(path, ".yml") && !strings.HasSuffix(path, ".yaml") {
			continue
		}
		reviewed, err := gitOutput(ctx, root, nil, "show", reviewedTree+":"+path)
		if err != nil {
			continue
		}
		filename := filepath.Join(root, filepath.FromSlash(path))
		current, err := os.ReadFile(filename)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read maintained workflow %s: %w", path, err)
		}
		updated := preserveWorkflowUseComments(reviewed, string(current))
		if updated == string(current) {
			continue
		}
		info, err := os.Stat(filename)
		if err != nil {
			return fmt.Errorf("inspect maintained workflow %s: %w", path, err)
		}
		if err := os.WriteFile(filename, []byte(updated), info.Mode().Perm()); err != nil {
			return fmt.Errorf("restore comments in workflow %s: %w", path, err)
		}
	}
	return nil
}

func preserveWorkflowUseComments(reviewed, maintained string) string {
	originalNodes := workflowUseNodesFromContents(reviewed)
	maintainedNodes := workflowUseNodesFromContents(maintained)
	if len(originalNodes) == 0 || len(originalNodes) != len(maintainedNodes) {
		return maintained
	}
	originalLines := strings.Split(reviewed, "\n")
	maintainedLines := strings.Split(maintained, "\n")
	var replacements []workflowUseReplacement
	for i, originalNode := range originalNodes {
		lineIndex, line, _, end, ok := workflowUseNodeBounds(originalLines, originalNode)
		if !ok {
			continue
		}
		comment := strings.TrimSpace(line[end:])
		if !strings.HasPrefix(comment, "#") {
			continue
		}
		maintainedIndex, maintainedLine, _, maintainedEnd, ok := workflowUseNodeBounds(maintainedLines, maintainedNodes[i])
		if !ok || maintainedIndex != lineIndex {
			return maintained
		}
		if strings.HasPrefix(strings.TrimSpace(maintainedLine[maintainedEnd:]), "#") {
			continue
		}
		replacements = append(replacements, workflowUseReplacement{
			lineIndex: maintainedIndex,
			start:     maintainedEnd,
			end:       maintainedEnd,
			value:     " " + comment,
		})
	}
	applyWorkflowUseReplacements(maintainedLines, replacements)
	return strings.Join(maintainedLines, "\n")
}

func workflowUseNodesFromContents(contents string) []*yaml.Node {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &document); err != nil || len(document.Content) == 0 {
		return nil
	}
	jobs := yamlMappingValue(document.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	return workflowUseNodes(jobs)
}

func readGitTreeEntry(ctx context.Context, root, tree, path string) (string, string, error) {
	entry, err := gitOutput(ctx, root, nil, "ls-tree", tree, "--", path)
	if err != nil {
		return "", "", err
	}
	fields := strings.Fields(entry)
	if len(fields) < 3 {
		return "", "", fmt.Errorf("tree entry for %s is missing", path)
	}
	return fields[0], fields[1], nil
}

type workflowUseReplacement struct {
	lineIndex int
	start     int
	end       int
	value     string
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
	replacements := collectWorkflowUseReplacements(lines, jobs)
	applyWorkflowUseReplacements(lines, replacements)
	return strings.Join(lines, "\n")
}

func collectWorkflowUseReplacements(lines []string, jobs *yaml.Node) []workflowUseReplacement {
	var replacements []workflowUseReplacement
	for _, node := range workflowUseNodes(jobs) {
		if replacement, ok := workflowUseReplacementForNode(lines, node); ok {
			replacements = append(replacements, replacement)
		}
	}
	return replacements
}

func workflowUseNodes(jobs *yaml.Node) []*yaml.Node {
	var nodes []*yaml.Node
	for i := 1; i < len(jobs.Content); i += 2 {
		job := jobs.Content[i]
		if job.Kind == yaml.MappingNode {
			nodes = append(nodes, workflowUsesFromJob(job)...)
		}
	}
	return nodes
}

func workflowUsesFromJob(job *yaml.Node) []*yaml.Node {
	var nodes []*yaml.Node
	if uses := yamlMappingValue(job, "uses"); uses != nil {
		nodes = append(nodes, uses)
	}
	steps := yamlMappingValue(job, "steps")
	if steps != nil && steps.Kind == yaml.SequenceNode {
		nodes = append(nodes, workflowUsesFromSteps(steps)...)
	}
	return nodes
}

func workflowUsesFromSteps(steps *yaml.Node) []*yaml.Node {
	var nodes []*yaml.Node
	for _, step := range steps.Content {
		if step.Kind != yaml.MappingNode {
			continue
		}
		if uses := yamlMappingValue(step, "uses"); uses != nil {
			nodes = append(nodes, uses)
		}
	}
	return nodes
}

func applyWorkflowUseReplacements(lines []string, replacements []workflowUseReplacement) {
	sort.Slice(replacements, func(i, j int) bool {
		if replacements[i].lineIndex != replacements[j].lineIndex {
			return replacements[i].lineIndex > replacements[j].lineIndex
		}
		return replacements[i].start > replacements[j].start
	})
	for _, replacement := range replacements {
		line := lines[replacement.lineIndex]
		lines[replacement.lineIndex] = line[:replacement.start] + replacement.value + line[replacement.end:]
	}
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

func workflowUseReplacementForNode(lines []string, node *yaml.Node) (workflowUseReplacement, bool) {
	lineIndex, line, start, end, ok := workflowUseNodeBounds(lines, node)
	if !ok {
		return workflowUseReplacement{}, false
	}
	value, quote := unquoteWorkflowScalar(line[start:end])
	normalized, ok := normalizeWorkflowActionReference(value)
	if !ok {
		return workflowUseReplacement{}, false
	}
	return workflowUseReplacement{
		lineIndex: lineIndex,
		start:     start,
		end:       end,
		value:     quoteWorkflowScalar(normalized, quote),
	}, true
}

func workflowUseNodeBounds(lines []string, node *yaml.Node) (int, string, int, int, bool) {
	if node == nil || node.Kind != yaml.ScalarNode || !strings.Contains(node.Value, "@") || node.Line < 1 || node.Line > len(lines) {
		return 0, "", 0, 0, false
	}
	lineIndex := node.Line - 1
	line := lines[lineIndex]
	start := node.Column - 1
	end := yamlScalarEnd(line, start)
	if start < 0 || end <= start || end > len(line) {
		return 0, "", 0, 0, false
	}
	return lineIndex, line, start, end, true
}

func unquoteWorkflowScalar(raw string) (string, byte) {
	if len(raw) >= 2 && (raw[0] == '"' || raw[0] == '\'') && raw[len(raw)-1] == raw[0] {
		return raw[1 : len(raw)-1], raw[0]
	}
	return raw, 0
}

func normalizeWorkflowActionReference(value string) (string, bool) {
	at := strings.LastIndex(value, "@")
	if at < 0 {
		return "", false
	}
	return value[:at+1] + "<ACTION_VERSION>", true
}

func quoteWorkflowScalar(value string, quote byte) string {
	if quote == 0 {
		return value
	}
	return string(quote) + value + string(quote)
}

func yamlScalarEnd(line string, start int) int {
	if start >= len(line) {
		return start
	}
	if quote := line[start]; quote == '"' || quote == '\'' {
		return quotedYAMLScalarEnd(line, start, quote)
	}
	return plainYAMLScalarEnd(line, start)
}

func quotedYAMLScalarEnd(line string, start int, quote byte) int {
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

func plainYAMLScalarEnd(line string, start int) int {
	for i := start; i < len(line); i++ {
		if line[i] == ' ' || line[i] == '\t' || line[i] == '#' || line[i] == ',' || line[i] == '}' || line[i] == ']' {
			return i
		}
	}
	return len(line)
}

// RunAll processes local repositories sequentially beneath ~/github. It never
// clones repositories and continues after per-repository failures so independent
// work can complete. The discovery root is intentionally fixed.
func (a *App) RunAll(ctx context.Context, opts Options) error {
	root, err := localRepositoryRoot()
	if err != nil {
		return err
	}
	repositories, err := discoverRepositories(root)
	if err != nil {
		return err
	}
	if len(repositories) == 0 {
		return fmt.Errorf("no local Git repositories found beneath %s", root)
	}
	if opts.ActionLock && !opts.DryRun {
		if repository := firstRepositoryWithActionsLockInputs(repositories); repository != "" {
			opts, err = a.prepareBatchOptions(ctx, opts, repository)
			if err != nil {
				return err
			}
		}
	}
	return a.runRepositories(ctx, opts, repositories)
}

func firstRepositoryWithActionsLockInputs(repositories []string) string {
	for _, repository := range repositories {
		hasInputs, err := hasActionsLockInputs(repository)
		if err == nil && hasInputs {
			return repository
		}
	}
	return ""
}

func localRepositoryRoot() (string, error) {
	home, err := currentUserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	root, err := filepath.Abs(filepath.Join(home, "github"))
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	return root, nil
}

func (a *App) prepareBatchOptions(ctx context.Context, opts Options, firstRepository string) (Options, error) {
	if !opts.ActionLock || opts.DryRun {
		return opts, nil
	}
	if err := prepareBatchActionLock(ctx, firstRepository, a.Out); err != nil {
		return opts, err
	}
	opts.skipImporterUpdate = true
	return opts, nil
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
	_, _ = fmt.Fprintln(out, "✓ Actions Importer extension updated once for the batch")
	return nil
}

func (a *App) runRepositories(ctx context.Context, opts Options, repositories []string) error {
	var failed, failureDetails, skipped []string
	for _, repository := range repositories {
		_, _ = fmt.Fprintf(a.Out, "\n=== %s ===\n", repository)
		if err := a.runAt(ctx, opts, repository); err != nil {
			if errors.Is(err, ErrNoChanges) {
				_, _ = fmt.Fprintf(a.Out, "↷ %s: skipped (no changes)\n", repository)
				skipped = append(skipped, repository)
				continue
			}
			_, _ = fmt.Fprintf(a.Out, "✗ %s: %v\n", repository, err)
			failed = append(failed, repository)
			failureDetails = append(failureDetails, fmt.Sprintf("%s: %v", repository, err))
		}
	}
	completed := len(repositories) - len(skipped) - len(failed)
	_, _ = fmt.Fprintf(a.Out, "\nCompleted: %d; skipped: %d; failed: %d.\n", completed, len(skipped), len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d repositories failed: %s", len(failed), len(repositories), strings.Join(failureDetails, "; "))
	}
	return nil
}

// ErrNoChanges marks a repository that has nothing to commit. Batch runs treat
// this as a skip rather than a failure.
var ErrNoChanges = errors.New("working tree has no changes to commit")
