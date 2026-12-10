package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/TheRuneForge/gh-kamikaze/internal/app"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gh-kamikaze:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) >= 2 && args[0] == "config" && args[1] == "init" {
		return runConfigInit(args[2:])
	}
	fs := flag.NewFlagSet("kamikaze", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var opts app.Options
	fs.StringVar(&opts.Profile, "profile", "default", "select a built-in or user-defined workflow profile")
	fs.StringVar(&opts.Config, "config", "", "configuration file (default: ~/.config/gh/extensions/gh-kamikaze/config.json)")
	fs.BoolVar(&opts.All, "all", false, "run sequentially in local repositories beneath --root")
	fs.StringVar(&opts.Root, "root", "", "repository discovery root for --all (default: ~/github)")
	fs.BoolVar(&opts.ActionLock, "action-lock", false, "run gh actions-importer update followed by gh actions-lock")
	fs.BoolVar(&opts.ActionLock, "al", false, "short alias for --action-lock")
	fs.BoolVar(&opts.NoActionLock, "no-action-lock", false, "disable Actions Lock even when selected by the profile")
	fs.BoolVar(&opts.NoInteractive, "no-interactive", false, "disable all prompts; fail when a decision is required")
	fs.BoolVar(&opts.Quiet, "quiet", false, "disable prompts and informational output; errors remain visible")
	fs.BoolVar(&opts.Quiet, "silent", false, "alias for --quiet")
	fs.BoolVar(&opts.UseDefault, "use-default", false, "use defaults for missing, invalid, or conflicting configuration values")
	fs.StringVar(&opts.Message, "message", "", "commit message (bypasses generation)")
	fs.BoolVar(&opts.AI, "ai", false, "use the optional Claude Code CLI to generate the commit message")
	fs.StringVar(&opts.Branch, "branch", "", "explicit branch name (default: kamikaze/<commit-subject>)")
	fs.StringVar(&opts.Base, "base", "", "PR base branch (default: detected repository default branch)")
	fs.StringVar(&opts.Remote, "remote", "origin", "git remote to push to")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "show the proposed operation without changing the repository")
	fs.BoolVar(&opts.Yes, "yes", false, "skip the confirmation prompt")
	fs.BoolVar(&opts.Yes, "auto", false, "alias for --yes; skip the confirmation prompt")
	fs.BoolVar(&opts.NoAutoMerge, "no-auto-merge", false, "create the PR but do not enable auto-merge")
	fs.BoolVar(&opts.Draft, "draft", false, "create a draft PR (requires --no-auto-merge)")
	fs.BoolVar(&opts.KeepBranch, "keep-branch", false, "do not ask GitHub to delete the branch after merge")
	fs.BoolVar(&opts.Version, "version", false, "print version")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "gh kamikaze — from working tree to pull request\n\nUsage:\n  gh kamikaze [flags]\n  gh kamikaze config init [--config PATH]\n\nConfiguration command:\n  config init creates gh-kamikaze.conf and config.json with all current profile settings.\n  It never overwrites existing files.\n  If both files differ, choose which file to use; option 3 cancels.\n\nProfiles:\n  --profile NAME selects a profile from gh-kamikaze.conf or config.json. The built-in 'default' profile adds no maintenance steps.\n  User-defined profiles may enable optional steps such as Actions Lock.\n\nConfiguration:\n  gh-kamikaze.conf is the editable configuration; config.json is its normalized representation.\n  If both files differ, choose which one is authoritative. Missing defaults are added with an informational message.\n\nActions Lock:\n  -al, --action-lock runs 'gh actions-importer update' and then 'gh actions-lock'.\n  --no-action-lock disables it, including when enabled by the selected profile.\n\nAutomation:\n  --no-interactive disables prompts and fails if a decision is required.\n  --quiet / --silent disable prompts and informational output; errors remain visible.\n  --use-default resolves recoverable configuration issues using defaults.\n  --yes is still required to approve the Git/PR operation.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if opts.Version {
		fmt.Println(version)
		return nil
	}
	actionLockSet := false
	noActionLockSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "action-lock", "al":
			actionLockSet = true
		case "no-action-lock":
			noActionLockSet = true
		}
	})
	actionLockValue := opts.ActionLock
	noActionLockValue := opts.NoActionLock
	if actionLockSet && noActionLockSet {
		return fmt.Errorf("--action-lock and --no-action-lock cannot be used together")
	}
	if opts.Quiet {
		opts.NoInteractive = true
	}
	cfg, err := app.LoadConfigWithOptions(opts.Config, os.Stdin, os.Stdout, app.ConfigLoadOptions{
		NoInteractive: opts.NoInteractive,
		Quiet:         opts.Quiet,
		UseDefault:    opts.UseDefault,
		DryRun:        opts.DryRun,
	})
	if err != nil {
		return err
	}
	profile, err := app.ResolveProfile(opts.Profile, cfg.Profiles)
	if err != nil {
		return err
	}
	applyProfileFlags(&opts, profile, actionLockSet, actionLockValue, noActionLockSet, noActionLockValue)
	return app.New().Run(context.Background(), opts)
}

func applyProfileFlags(opts *app.Options, profile app.ProfileSettings, actionLockSet, actionLockValue, noActionLockSet, noActionLockValue bool) {
	opts.ActionLock = profile.ActionLock
	if actionLockSet {
		opts.ActionLock = actionLockValue
	}
	if noActionLockSet {
		opts.ActionLock = !noActionLockValue
	}
}

func runConfigInit(args []string) error {
	fs := flag.NewFlagSet("kamikaze config init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	path := fs.String("config", "", "configuration file to create (default: ~/.config/gh/extensions/gh-kamikaze/config.json)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Create gh-kamikaze.conf and config.json with all current defaults.")
		fmt.Fprintln(fs.Output(), "\nUsage:\n  gh kamikaze config init [--config PATH]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	created, err := app.InitConfig(*path)
	if err != nil {
		return err
	}
	fmt.Printf("Created configuration files:\n  %q\n  %q\n", created, app.DefaultConfPath(created))
	return nil
}
