# Contributing

Contributions are welcome. Please keep changes focused and explain user-visible behavior in the pull request.

## Before opening a pull request

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
go build ./cmd/gh-kamikaze
```

## Design expectations

- Prefer the Go standard library; avoid adding dependencies for simple process or string handling.
- Never discard or silently rewrite a user's working tree, index, commits, or branches.
- Never force-push or bypass GitHub branch protection.
- Keep external side effects ordered and report partial progress accurately.
- Add tests for argument validation, branch naming, error handling, and Git state transitions.
- Document any new command flag and its default behavior.

## Pull requests

Use a Conventional Commit-style title where practical. Include the problem, behavior change, tests run, and any security or compatibility implications.

## GitHub Actions dependency pinning

Keep readable, reviewed release tags in workflow `uses:` references. The workflow dependency lockfile is the source of the immutable commit pins, including transitive action dependencies. Do not manually SHA-pin actions in YAML when they are covered by the lockfile. When a workflow is added or changed, maintainers must regenerate the lockfile with the official extension:

```sh
gh extension install github/gh-actions-lock
gh actions-lock
gh actions-lock --verify
```

Do not hand-edit `.github/workflows/actions.lock`. Generate it after the repository has been created and authenticated GitHub CLI access is available, then commit it with the workflow changes. The CI workflow automatically runs `gh actions-lock --verify` once the lockfile exists. Keep GitHub's Require lockfile policy inactive until that initial lockfile has been generated and verified.
