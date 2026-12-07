# Changelog

All notable changes to this project will be documented here.

## Unreleased

- Initial implementation of the `gh kamikaze` workflow.
- Temporary-index planning and non-mutating dry-run support.
- Conventional Commit generation through the local Claude Code CLI, with manual-message fallback.
- Branch creation, push, autofilled PR creation, and squash auto-merge.
- Guardrails for branch collisions, stale bases, in-progress Git operations, and partial failures.
