# Development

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

Workflow files intentionally use readable release tags rather than duplicating SHA pins in YAML. Once `.github/workflows/actions.lock` is generated, it records the exact commits and transitive action dependencies. GitHub explicitly treats a valid lockfile as satisfying the separate **Require actions to be pinned to a full-length commit SHA** policy for onboarded workflows; the YAML does not need SHA references. This is why the project keeps both policies compatible without forcing bots to rewrite `uses:` lines. See [GitHub's lockfile documentation](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles) and [Contributing](https://github.com/TheRuneForge/gh-kamikaze/blob/main/CONTRIBUTING.md).

The lockfile is intentionally generated during authenticated repository bootstrap with the official `gh actions-lock` extension, never hand-written. CI automatically verifies it once present. Keep GitHub's Require lockfile policy inactive until the initial lockfile has been generated and verified.
