# What it does

Run this from the root of a Git repository:

```sh
gh kamikaze
```

By default it:

1. Inspects the current repository, branch, remote, and default PR base.
2. Builds a temporary Git index to inspect **all staged, unstaged, and untracked non-ignored changes** without changing your real index.
3. Generates a conservative Conventional Commit message locally from changed file paths. No AI service, network request, or extra executable is used.
4. Derives a branch name such as `kamikaze/verify-workflow-lockfiles` from the commit subject.
5. Shows the proposed operation and asks for confirmation.
6. Creates the branch without resetting or overwriting an existing branch.
7. Stages the complete working tree and verifies it has not changed since the plan was prepared.
8. Creates one commit and pushes the branch to the selected remote.
9. Creates a PR using `gh pr create --fill-verbose`, so the title and description are populated from the commit subject and body.
10. Enables GitHub-native squash auto-merge using `gh pr merge --squash --auto`, if the base branch requires status checks or reviews.

GitHub still enforces the repository's required reviews, status checks, and rulesets. Enabling auto-merge does **not** bypass them. `gh` merges at once when nothing is required, so without required status checks or reviews, or if that cannot be read, the PR is left open. The repository must permit auto-merge and squash merging; if it does not, the PR is still created and the extension reports the auto-merge failure.
