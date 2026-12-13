# Requirements

- Git 2.23 or newer (`git switch` is used).
- GitHub CLI (`gh`) authenticated for the target repository (`gh auth status` is checked before any write operation).
- A Git repository with at least one commit and a pushable remote (defaults to `origin`).

By default, commit-message generation is deterministic and local. It uses changed file names to produce a conservative Conventional Commit subject; it does not attempt to infer implementation details from source code. It works offline and does not require Claude Code. For an AI-generated message, install and authenticate Claude Code, then opt in explicitly with `--ai`. When enabled, the diff is passed to the local `claude` process through standard input and is subject to that CLI's configuration and data-handling terms. **Review the diff before using `--ai` if it may contain secrets or sensitive data.**

You can also provide a message yourself:

```sh
gh kamikaze --message "fix(auth): reject expired refresh tokens"
```

The message must follow Conventional Commits. The subject is limited to 72 characters and body lines to 100 characters.
