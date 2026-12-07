# Security Policy

Please do not report exploitable vulnerabilities in public issues. Use GitHub's private vulnerability reporting for this repository when it is enabled, or contact the repository owner privately.

## Security considerations

`gh-kamikaze` invokes local `git`, `gh`, and (unless `--message` is supplied) `claude` executables. It operates on the current repository and pushes to the selected Git remote. Review the source before installing an extension, and review `git status` and the proposed commit before confirming.

The diff is passed to the user's local Claude Code CLI for commit-message generation. Users are responsible for ensuring that their Claude Code configuration is appropriate for the contents of the diff.
