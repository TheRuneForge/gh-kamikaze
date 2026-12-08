# Release and build records

Each GitHub Actions run records the environment used to test or build the project.

## CI runs

The CI workflow creates `release-environment.txt` and uploads it as the
`environment-record` artifact. CI artifacts are retained for 14 days for
short-term inspection of a particular run.

## Published releases

When a `v*` tag is pushed, the Release workflow records the environment
before compiling the extension. It attaches `release-environment.txt`
to the GitHub Release alongside the precompiled binaries.

The record includes:

- UTC timestamp, repository, full commit SHA, ref, workflow and run identifiers
- GitHub-hosted runner OS, architecture and image identifiers when exposed
- operating-system release information and kernel details
- versions of relevant tools installed on the runner
- the installed Debian package inventory and its package count

The record captures the environment actually used rather than pinning the
hosted runner image or every preinstalled tool version in workflow
configuration. GitHub-hosted runner images change over time, so this record
improves traceability but does not by itself guarantee a byte-for-byte
reproducible rebuild.

The report contains environment metadata only. It does not dump environment
variables or GitHub secrets.
