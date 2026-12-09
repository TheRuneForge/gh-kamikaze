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
	fs := flag.NewFlagSet("kamikaze", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var opts app.Options
	fs.StringVar(&opts.Profile, "profile", "standard", "workflow profile: standard or maintenance")
	fs.BoolVar(&opts.All, "all", false, "run sequentially in local repositories beneath --root")
	fs.StringVar(&opts.Root, "root", "", "repository discovery root for --all (default: ~/github)")
	fs.StringVar(&opts.Message, "message", "", "commit message (bypasses generation)")
	fs.BoolVar(&opts.AI, "ai", false, "use the optional Claude Code CLI to generate the commit message")
	fs.StringVar(&opts.Branch, "branch", "", "explicit branch name (default: kamikaze/<commit-subject>)")
	fs.StringVar(&opts.Base, "base", "", "PR base branch (default: detected repository default branch)")
	fs.StringVar(&opts.Remote, "remote", "origin", "git remote to push to")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "show the proposed operation without changing the repository")
	fs.BoolVar(&opts.Yes, "yes", false, "skip the confirmation prompt")
	fs.BoolVar(&opts.Yes, "auto", false, "alias for --yes; skip the confirmation prompt")
	fs.BoolVar(&opts.Force, "force", false, "force-refresh an existing Actions lockfile; never bypass Git safety checks")
	fs.BoolVar(&opts.ActionsLockInit, "actions-lock-init", false, "explicitly allow creating a missing Actions lockfile")
	fs.BoolVar(&opts.NoActionsLock, "no-actions-lock", false, "skip Actions lockfile work")
	fs.BoolVar(&opts.NoAutoMerge, "no-auto-merge", false, "create the PR but do not enable auto-merge")
	fs.BoolVar(&opts.Draft, "draft", false, "create a draft PR (requires --no-auto-merge)")
	fs.BoolVar(&opts.KeepBranch, "keep-branch", false, "do not ask GitHub to delete the branch after merge")
	fs.BoolVar(&opts.Version, "version", false, "print version")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "gh kamikaze — from working tree to pull request\n\nUsage:\n  gh kamikaze [flags]\n\nFlags:\n")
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
	return app.New().Run(context.Background(), opts)
}
