# gh-kamikaze

> From uncommitted changes to a pull request with one command. Several opportunities for regret.

`gh-kamikaze` is an independent, third-party GitHub CLI extension (not affiliated with or endorsed by GitHub) that turns the current working tree into a branch, a Conventional Commit, a pushed branch, and a pull request, with squash auto-merge enabled if the base branch requires status checks or reviews.

It is deliberately boring about safety, despite the name.

## What it does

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

GitHub still enforces the repository's required reviews, status checks, and rulesets. This repository does not use a merge queue. Enabling auto-merge does **not** bypass them. `gh` merges at once when nothing is required, so the extension enables auto-merge only if the base branch requires status checks or reviews; otherwise, or if that cannot be read, the PR is left open. The repository must permit auto-merge and squash merging; if it does not, the PR is still created and the extension reports the auto-merge failure.

## Requirements

- Git 2.23 or newer (`git switch` is used).
- GitHub CLI (`gh`) authenticated for the target repository (`gh auth status` is checked before any write operation).
- A Git repository with at least one commit and a pushable remote (defaults to `origin`).

By default, commit-message generation is deterministic and local. It uses changed file names to produce a conservative Conventional Commit subject; it does not attempt to infer implementation details from source code. It works offline and does not require Claude Code. For an AI-generated message, install and authenticate Claude Code, then opt in explicitly with `--ai`. When enabled, the diff is passed to the local `claude` process through standard input and is subject to that CLI's configuration and data-handling terms. **Review the diff before using `--ai` if it may contain secrets or sensitive data.**

You can also provide a message yourself:

```sh
gh kamikaze --message "fix(auth): reject expired refresh tokens"
```

The message must follow Conventional Commits. The subject is limited to 72 characters and body lines to 100 characters.

## Install

After a release is published:

```sh
gh extension install TheRuneForge/gh-kamikaze
```

For local development:

```sh
go build -o gh-kamikaze ./cmd/gh-kamikaze
gh extension install .
```

The local build creates the root executable that GitHub CLI expects for a locally installed precompiled extension. The binary is ignored by Git.

## Profiles and optional maintenance

Actions Lock is **not** part of the default workflow. Enable it explicitly with either spelling:

```sh
gh kamikaze --action-lock
gh kamikaze -al
```

This runs `gh actions-importer update` followed by `gh actions-lock`. The importer update runs once per invocation (once for `--all`); Actions Lock runs in each selected repository. The Actions Lock extension creates or updates the lockfile only when needed.

Initialize both configuration layers with all current defaults in the standard per-user configuration directory (~/.config/gh/extensions/gh-kamikaze/). The command creates parent directories and never overwrites existing files:

```sh
gh kamikaze config init
```

The command creates two files beside each other:

- `gh-kamikaze.conf`: human-editable variables with comments.
- `config.json`: normalized JSON read by the extension.

Actions Lock defaults to disabled. You can add named profiles in either file.

Profiles can be defined in either configuration layer. The editable `gh-kamikaze.conf` uses one variable per line. Each profile's Actions Lock setting is represented by a dotted variable path:

```ini
# Enable Actions Lock for this profile.
PROFILE.workflow-security.ACTION_LOCK=true

# Keep Actions Lock disabled for routine maintenance.
PROFILE.routine.ACTION_LOCK=false
```

The same settings in `config.json` are represented as JSON:

```json
{
  "profiles": {
    "workflow-security": {
      "action_lock": true
    },
    "routine": {
      "action_lock": false
    }
  }
}
```

Whitespace around `=` is optional. Values may be unquoted, single-quoted, or double-quoted. Full-line and trailing `#` comments are supported. When both files differ, the extension asks whether to use `.conf`, use JSON, or cancel. It never silently chooses a source. Missing defaults are added and reported; invalid values cause an error rather than being silently replaced. In interactive mode, an invalid boolean value offers `true`, `false (default)`, or cancel. Existing comments are preserved when the files are updated.

Prompts are also automatically disabled when standard input is not a terminal, so redirected/scripted runs never wait for configuration input. Use `--no-interactive` to enforce this explicitly while retaining normal output; a decision that cannot be made safely returns an error. Use `--quiet` (or `--silent`) to disable prompts and informational output while keeping errors on stderr. Add `--use-default` to recover from missing, invalid, or conflicting configuration values using their defaults. Structural errors such as malformed JSON and file I/O failures remain fatal. `--use-default` does not approve the Git/PR operation; use `--yes` separately when that operation should run unattended.

Use them by name:

```sh
gh kamikaze --profile workflow-security
gh kamikaze --profile routine
gh kamikaze --profile workflow-security --no-action-lock
gh kamikaze --profile routine --action-lock
```

The built-in `default` profile adds no optional steps. Choose any profile names you want. Configuration is stored in the standard per-user directory (`~/.config/gh/extensions/gh-kamikaze/`). Configuration is optional; without either file, built-in defaults are used.

Precedence is: built-in defaults, then the selected config profile, then explicit CLI switches. CLI switches always win. `--no-action-lock` disables a profile's Actions Lock setting; `--action-lock` (or `-al`) enables it.

Use `--all` to process local repositories sequentially beneath `~/github`. The discovery root is fixed to this directory so repository discovery cannot be redirected to an arbitrary filesystem path. Repositories with no changes are skipped; failures are reported while the remaining repositories continue. One-off file operations such as removing selected workflow files or copying a repository-specific `stale.yml` remain ordinary working-tree changes and are not built into profiles.

## Flags

| Flag | Default | Description |
|---|---|---|
| `config init` | — | Create both `gh-kamikaze.conf` and `config.json` in the standard per-user configuration directory; refuses to overwrite. |
| `--profile` | `default` | Select the built-in default or a user-defined profile. |
| `--action-lock`, `-al` | `false` | Run `gh actions-importer update` and then `gh actions-lock`. |
| `--no-action-lock` | `false` | Disable Actions Lock, overriding the selected profile. |
| `--no-interactive` | `false` | Disable prompts; fail if a decision is required. |
| `--quiet`, `--silent` | `false` | Disable prompts and informational output; errors remain visible. |
| `--use-default` | `false` | Use defaults for missing, invalid, or conflicting configuration values. |
| `--all` | `false` | Process local repositories sequentially beneath `~/github`. |
| `--auto` | `false` | Alias for `--yes`; skip confirmation prompts. |
| `--dry-run` | `false` | Show the planned operation without changing the repository. |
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
gh kamikaze --auto

# Script mode: no prompts; fail if configuration needs a decision
gh kamikaze --no-interactive --yes

# Quiet script mode with recoverable config errors falling back to defaults
gh kamikaze --quiet --use-default --yes

# Run Actions Lock explicitly
gh kamikaze -al --dry-run

# Use a custom profile and override its setting for this run
gh kamikaze --profile workflow-security --no-action-lock

# Opt in to Claude Code for a more descriptive generated message
gh kamikaze --ai

# Use a manually written commit message
gh kamikaze --message "feat(cli): add repository workflow automation"

# Create a PR but do not enable auto-merge
gh kamikaze --no-auto-merge

# Explicitly target another base branch
gh kamikaze --base release/2.x
```

## Safety model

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

## Pull request content

`--fill-verbose` uses the commit subject as the PR title and the commit message/body as the PR description. It does not generate a second, independent AI summary. This keeps the commit and PR narratives aligned. Repository-specific PR templates are not currently merged into the generated description.

## Release environment record

Every CI run uploads an `environment-record` artifact containing the runner image, operating system, tool versions, Git commit and installed Debian package inventory. The release workflow attaches the same `release-environment.txt` record to each published GitHub Release. See [Release and build records](docs/RELEASES.md) for the contents and retention details.

## Development

```sh
make test
make build
./gh-kamikaze --help
```

Run the test suite and static analysis:

```sh
go test ./...
go vet ./...
```

The Go module dependencies are listed in `go.mod` and locked in `go.sum`.

### Workflow supply-chain policy

Workflow files intentionally use readable release tags rather than duplicating SHA pins in YAML. Once `.github/workflows/actions.lock` is generated, it records the exact commits and transitive action dependencies. GitHub explicitly treats a valid lockfile as satisfying the separate **Require actions to be pinned to a full-length commit SHA** policy for onboarded workflows; the YAML does not need SHA references. This is why the project keeps both policies compatible without forcing bots to rewrite `uses:` lines. See [GitHub's lockfile documentation](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles) and [Contributing](CONTRIBUTING.md).

The lockfile is intentionally generated during authenticated repository bootstrap with the official `gh actions-lock` extension, never hand-written. CI automatically verifies it once present. Keep GitHub's Require lockfile policy inactive until the initial lockfile has been generated and verified.

## License

MIT. See [LICENSE](LICENSE).

## Sponsors & open-source support

<p align="center">
  <a href="https://www.coderabbit.ai/oss">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://www.coderabbit.ai/content/assets/white-typemark.svg">
      <img src="https://www.coderabbit.ai/content/assets/orange-typemark.svg" width="280" alt="CodeRabbit">
    </picture>
  </a>
</p>

<p align="center"><strong>CodeRabbit · Open-source code review support</strong><br>
AI-powered pull-request reviews through CodeRabbit's open-source program for eligible public repositories.</p>

> **Transparency:** Product access, free plans and eligibility for open-source programs are not the same as direct financial sponsorship. This section does not imply a cash contribution or endorsement unless explicitly stated.

### Tools & services

| Area | Provider | Support or offering |
| --- | --- | --- |
| Code review & AI | [DeepSource](https://deepsource.com/pricing/) | Open-source plan for public repositories; AI Review and Autofix are usage-priced. |
| Code review & AI | [OpenAI / Codex](https://developers.openai.com/community/codex-for-oss) | Codex for Open Source accepts maintainer applications; benefits depend on selection. |
| Code review & AI | [Anthropic / Claude](https://claude.com/contact-sales/claude-for-oss) | Claude for Open Source offers benefits to selected eligible maintainers. |
| Security & quality | [Semgrep](https://semgrep.dev/pricing/) | Free Edition for code and supply-chain scanning; plan limits apply. |
| Security & quality | [Socket](https://socket.dev/use-case/open-source-security) | Open-source dependency risk analysis, with an optional local firewall product. |
| Security & quality | [SonarSource](https://www.sonarsource.com/open-source/) | SonarQube Cloud open-source offering for eligible projects. |
| Security & quality | [Mend / Renovate](https://github.com/apps/renovate) | Free Renovate GitHub app for public and private repositories; can also be self-hosted. |
| Infrastructure | [Cloudflare](https://www.cloudflare.com/lp/project-alexandria/) | Project Alexandria credits for qualifying projects; Workers Builds also has a free-plan allowance. |
| Infrastructure | [Docker](https://www.docker.com/community/open-source/-application/) | Sponsored Open Source program for eligible projects; approval is required. |
| Infrastructure & collaboration | [GitHub](https://github.com/) | Hosts the repositories and collaboration tools. GitHub Sponsors is a funding platform, not a sponsorship from GitHub. |
| Collaboration | [Slack](https://slack.com/pricing) | Free plan for team collaboration; a general free tier, not a dedicated open-source sponsorship. |

The tools and offers above are organization-wide acknowledgements; availability, eligibility and limits vary by provider and may change. Not every product is necessarily enabled in every repository.
