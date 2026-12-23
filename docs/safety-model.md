# Safety model

The command is intentionally opinionated, but it should not be destructive:

- It never uses `git switch -C`, `git reset`, `git clean`, force-push, or branch overwrite operations.
- It refuses to reuse an existing local or remote branch name.
- It does not alter the user's real Git index while preparing the plan or running `--dry-run`.
- It asks for confirmation before committing, pushing, creating a PR, and enabling auto-merge. `--yes` is an explicit opt-out from that prompt.
- It checks that the staged snapshot still matches the reviewed diff before committing.
- It stops on the first failed step and reports what has already happened. It does not attempt a speculative rollback that could destroy work.
- It refuses to run during an in-progress merge, rebase, cherry-pick, or revert.
- Before an implicit PR, it verifies that the local remote-tracking default branch is present and up to date. It refuses to run from a stale local base branch, or from a non-default branch that already contains commits not present in the default branch. Pass `--base` to make an intentional stacked-PR decision explicit.
- If the current default branch itself has local commits not yet on the remote, it reports how many will also be included in the PR before asking for confirmation.
- Auto-merge is enabled by default if the base branch requires status checks or reviews; GitHub remains responsible for evaluating all merge requirements.

`git add -A` semantics are intentional: every non-ignored change in the working tree is included in the one commit, including changes that were already staged. Review `git status` before running the command. If you want to split unrelated changes, do that before using `gh kamikaze`.

### Failure recovery

The extension does not hide partial progress:

- If branch creation fails, the current branch and working tree are left alone.
- If commit fails, the new branch and staged changes remain available for correction.
- If push fails, the local commit remains on the new branch.
- If PR creation fails, the pushed branch remains available; retry with `gh pr create --fill-verbose`.
- If auto-merge setup fails, the PR remains open and its URL is printed in the error.
