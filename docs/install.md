# Install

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
