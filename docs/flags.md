# Flags

| Flag | Default | Description |
|---|---|---|
| `--dry-run` | `false` | Show the planned branch, commit, and PR operation. Does not stage, switch branches, commit, or push. |
| `--yes` | `false` | Skip the interactive confirmation. Useful for deliberate automation. |
| `--message` | generated locally | Supply the full commit message and bypass generation. |
| `--ai` | `false` | Opt in to Claude Code CLI for commit-message generation. Requires `claude` on `PATH`. |
| `--branch` | generated from commit subject | Set the branch name explicitly. |
| `--base` | detected default branch | Set the PR base branch explicitly. |
| `--remote` | `origin` | Select the Git remote to push to. |
| `--no-auto-merge` | `false` | Create the PR but leave it open without enabling auto-merge. |
| `--draft` | `false` | Create a draft PR. Must be combined with `--no-auto-merge`. |
| `--keep-branch` | `false` | Do not request branch deletion after a successful merge. |
| `--version` | — | Print the extension version. |

Examples:

```sh
# Inspect the proposed operation without changing the repository
gh kamikaze --dry-run

# Run without an interactive confirmation
gh kamikaze --yes

# Opt in to Claude Code for a more descriptive generated message
gh kamikaze --ai

# Use a manually written commit message
gh kamikaze --message "feat(cli): add repository workflow automation"

# Create a PR but do not enable auto-merge
gh kamikaze --no-auto-merge

# Explicitly target another base branch
gh kamikaze --base release/2.x
```
