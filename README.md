# gh-kamikaze

> From uncommitted changes to a pull request with one command. Several opportunities for regret.

`gh-kamikaze` is an independent, third-party GitHub CLI extension (not affiliated with or endorsed by GitHub) that turns the current working tree into a branch, a Conventional Commit, a pushed branch, and a pull request with squash auto-merge enabled.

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
10. Enables GitHub-native squash auto-merge using `gh pr merge --squash --auto`.

GitHub still enforces the repository's required reviews, status checks, rulesets, and merge queue. Enabling auto-merge does **not** bypass them. The repository must permit auto-merge and squash merging; if it does not, the PR is still created and the extension reports the auto-merge failure.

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

## Flags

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
- Auto-merge is enabled by default, but GitHub remains responsible for evaluating all merge requirements.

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

The project has no third-party Go module dependencies.

### Workflow supply-chain policy

Workflow files intentionally use readable release tags rather than duplicating SHA pins in YAML. Once `.github/workflows/actions.lock` is generated, it records the exact commits and transitive action dependencies. GitHub explicitly treats a valid lockfile as satisfying the separate **Require actions to be pinned to a full-length commit SHA** policy for onboarded workflows; the YAML does not need SHA references. This is why the project keeps both policies compatible without forcing bots to rewrite `uses:` lines. See [GitHub's lockfile documentation](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles) and [Contributing](CONTRIBUTING.md).

The lockfile is intentionally generated during authenticated repository bootstrap with the official `gh actions-lock` extension, never hand-written. CI automatically verifies it once present. Keep GitHub's Require lockfile policy inactive until the initial lockfile has been generated and verified.

## License

MIT. See [LICENSE](LICENSE).

## Sponsors & open-source support

<p align="center">
  <a href="https://coderabbit.link/er-kam">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/company-dark.svg">
      <img src="docs/assets/sponsors/company-light.svg" width="800" alt="Company sponsor: CodeRabbit">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://deepsource.com/pricing/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/deepsource-dark.svg">
      <img src="docs/assets/sponsors/deepsource-light.svg" width="800" alt="Open-source support: DeepSource">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://developers.openai.com/community/codex-for-oss">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/openai-dark.svg">
      <img src="docs/assets/sponsors/openai-light.svg" width="800" alt="Open-source support: OpenAI / Codex">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://claude.com/contact-sales/claude-for-oss">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/anthropic-dark.svg">
      <img src="docs/assets/sponsors/anthropic-light.svg" width="800" alt="Open-source support: Anthropic / Claude">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://semgrep.dev/pricing/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/semgrep-dark.svg">
      <img src="docs/assets/sponsors/semgrep-light.svg" width="800" alt="Open-source support: Semgrep">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://socket.dev/use-case/open-source-security">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/socket-dark.svg">
      <img src="docs/assets/sponsors/socket-light.svg" width="800" alt="Open-source support: Socket">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://www.sonarsource.com/open-source/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/sonarsource-dark.svg">
      <img src="docs/assets/sponsors/sonarsource-light.svg" width="800" alt="Open-source support: SonarSource">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://github.com/apps/renovate">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/renovate-dark.svg">
      <img src="docs/assets/sponsors/renovate-light.svg" width="800" alt="Open-source support: Renovate">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://www.cloudflare.com/lp/project-alexandria/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/cloudflare-dark.svg">
      <img src="docs/assets/sponsors/cloudflare-light.svg" width="800" alt="Open-source support: Cloudflare">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://www.docker.com/community/open-source/-application/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/docker-dark.svg">
      <img src="docs/assets/sponsors/docker-light.svg" width="800" alt="Open-source support: Docker">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://github.com/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/github-dark.svg">
      <img src="docs/assets/sponsors/github-light.svg" width="800" alt="Open-source support: GitHub">
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://slack.com/pricing">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/sponsors/slack-dark.svg">
      <img src="docs/assets/sponsors/slack-light.svg" width="800" alt="Open-source support: Slack">
    </picture>
  </a>
</p>

<p align="center"><sub>Free plans and open-source program access are not direct financial sponsorship or endorsement.</sub></p>
