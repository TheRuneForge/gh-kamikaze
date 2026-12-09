# Workflow profiles and maintenance orchestration

> Status: implementation contract for `feat/profiles-maintenance-workflow`.
> This document describes the intended behavior. It does not claim that the CLI
> already implements these options.

## Goals

- Replace long, repetitive flag combinations with named profiles.
- Keep the existing guarded working-tree-to-PR behavior as the default.
- Make maintenance steps explicit, ordered, idempotent where possible, and
  reviewable before any commit or push.
- Support running the same profile across multiple local repositories.
- Keep one-off file operations out of reusable profiles.

## CLI shape

```sh
gh kamikaze
gh kamikaze --profile standard
gh kamikaze --profile maintenance
gh kamikaze --profile maintenance --all --dry-run
gh kamikaze --profile maintenance --all --auto
gh kamikaze --profile maintenance --actions-lock-init
```

### Global flags

| Flag | Meaning |
|---|---|
| `--profile NAME` | Select a named profile. Defaults to `standard`. |
| `--all` | Run sequentially in all eligible local repositories discovered under the configured repository roots. |
| `--auto` | Skip interactive confirmation. Alias for the existing `--yes`. |
| `--force` | Re-run explicitly selected maintenance steps even when their normal change-detection says they are up to date. Never bypass safety checks or overwrite Git refs. |
| `--dry-run` | Print the resolved profile, repositories, steps, and proposed Git/PR actions without writing anything. |
| `--no-auto-merge` | Create PRs but leave them open. |
| `--actions-lock-init` | Explicitly permit creation of a missing Actions dependency lockfile. |
| `--no-actions-lock` | Disable lockfile work, even if the selected profile normally enables it. |

Existing flags such as `--message`, `--branch`, `--base`, `--remote`,
`--draft`, and `--keep-branch` remain available. Explicit CLI values override
profile defaults. Conflicting options must fail with a clear error rather than
silently choosing one.

## Built-in profiles

### `standard`

Preserves the current extension behavior:

- Inspect the current repository and working tree.
- Generate a local Conventional Commit message unless one is supplied.
- Create a new non-existing work branch.
- Commit the reviewed working-tree snapshot, push, create a PR, and enable
  squash auto-merge unless disabled.
- Do not run Actions Importer or Actions Lock maintenance.

### `maintenance`

Adds repository workflow maintenance before the Git snapshot is prepared:

1. Validate the repository and its Git state.
2. Run `gh actions-importer update` once per CLI invocation, not once per
   repository. This updates the local CLI extension, not repository files.
3. Inspect `.github/workflows/actions.lock`.
   - If it exists, run `gh actions-lock` to refresh it.
   - If it does not exist, skip it by default.
   - Create it only when `--actions-lock-init` is explicitly supplied.
   - `--no-actions-lock` always disables this step.
4. Capture all resulting repository changes in the normal reviewed snapshot.
5. Continue through the existing branch, commit, push, PR, and merge flow.

The extension must verify the installed Actions Lock command and its supported
behavior before invoking it. It must not hand-write the lockfile or infer that
a failed command succeeded.

## Profile resolution

Resolution order, from lowest to highest precedence:

1. Built-in profile defaults.
2. Optional user configuration defaults.
3. Explicit command-line flags.

User configuration should be a small, documented JSON file under the user's
GitHub CLI configuration directory. It must not require a new third-party Go
dependency. Built-in profiles must work without any configuration file.

Unknown profiles, malformed configuration, and invalid combinations fail
before repository changes are made. `--dry-run` prints the fully resolved
settings, including which values came from the profile and which were
overridden.

## Multi-repository behavior

- `--all` operates only on local Git repositories found beneath configured
  repository roots; it does not clone repositories or search arbitrary disks.
- Repository roots must be configurable. A sensible default is
  `~/github`, matching the user's existing local repository layout.
- Process repositories sequentially to limit resource use and make output
  deterministic.
- Skip archived repositories when that status is available from GitHub.
- Skip repositories with an active Git operation, unresolved conflicts, or
  unsafe/uncommitted state that the selected workflow cannot preserve.
- A failure in one repository is recorded and does not prevent independent
  repositories from being processed.
- Print a final per-repository summary with success, skipped, and failed
  states. Return a non-zero exit status if any repository failed.
- Never run `git reset`, `git clean`, force-push, branch overwrite, or
  destructive cleanup.

## Git and PR safety

- Fetch remote state before deciding whether the base branch needs updating.
- Only fast-forward a clean local default branch. Never merge or rebase
  implicitly.
- Create the work branch before repository-maintenance commands that modify
  tracked files, so generated changes are committed on the work branch.
- Prepare the final diff only after all selected maintenance steps have run.
- Recheck the staged snapshot before committing, preserving the existing
  extension's snapshot-integrity guarantee.
- Auto-merge being enabled is not the same as the PR being merged. Do not
  switch branches or report merge completion until GitHub confirms the merge.
- Cleanup must not delete a local branch while it is checked out or while the
  PR is still open.

## One-off operations are not profile behavior

Ad hoc commands such as removing selected workflow files or copying a
repository-specific `stale.yml` are ordinary user changes. They must not be
hard-coded into a profile, the multi-repository runner, or maintenance
orchestration.

## Required tests before release

- Profile defaults and CLI override precedence.
- Unknown profile and invalid flag combinations.
- Existing lockfile refresh; missing lockfile skip; explicit initial creation;
  explicit disable.
- Actions Importer update invoked once for a multi-repository run.
- Maintenance-generated changes included in the final commit snapshot.
- Dry-run performs no writes and reports the fully resolved plan.
- Multi-repository processing is sequential and continues after an individual
  repository failure.
- Dirty trees, active Git operations, conflicts, stale bases, and existing
  branch names remain protected.
- Auto-merge pending versus actually merged is reported accurately.
