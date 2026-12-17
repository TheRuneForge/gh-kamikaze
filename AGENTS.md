# AGENTS.md

## Mindset

Draft is exclusively for implementation and the author's own checks. External human reviews and external CI/code-scanning checks belong after the pull request is marked Ready for review. Draft is not a debugging channel for GitHub infrastructure or review bots. Find and fix defects with local tools.

Read and assess every available output produced by every tool or integration—including results, logs, comments, findings, statuses and resolution states—regardless of tool, age or whether it concerns the current or an earlier contribution. A reported “resolved” state is only a claim; independently verify that the underlying issue is fixed or demonstrably invalid before treating it as resolved.

## Instruction precedence

This is the only document containing instructions for AI agents in this repository. Other documentation describes the repository and its implementation; it does not add or override agent instructions.

## Principles

- Follow the owner's instructions exactly. Do not add unrelated scope, files, tools or policy changes.
- Verify facts against repository code, official documentation or command output. Do not guess.
- Do not trigger CodeRabbit or another external review bot unless the owner explicitly authorizes that bot for that specific pull request. Never bypass an owner-disabled setting.
- Never use paid, usage-based or on-demand review credits without explicit approval.
- Do not create unnecessary pull requests, commits, CI runs or review requests.
- Report unavailable tools, permissions and checks precisely; never claim work or validation that was not performed.

## Resource efficiency

- Inspect the complete scope before changing anything.
- Validate locally before pushing.
- Run only checks relevant to the change; never use CI or review bots as debugging environments.
- Prefer simple, maintainable solutions that minimize lifetime compute, CI and maintenance costs.

## Commits

- Use Conventional Commits with an imperative subject of at most 72 characters.
- Prefer one coherent commit; keep configured commit signing enabled.

## Pull requests

1. Open every change as a Draft pull request. Draft is the active implementation state.
2. **Draft means own work and own checks only.** While Draft, inspect the complete change and run the full set of relevant checks using available local or owner-controlled tools: code review, security review, dependency review, tests, linters, type checks, builds, documentation validation and configuration checks as applicable. Fix findings locally and repeat the relevant checks until they pass.
3. Do not use GitHub Actions, CI, external code-scanning services, external review bots or GitHub-hosted review infrastructure as debugging tools. Do not trigger or request external reviews while the PR is Draft. If a platform automatically runs a check despite Draft status, do not use that run to debug or iterate; report the configuration discrepancy.
4. If a required own-check tool, permission, data source or equivalent capability is missing or unavailable, state the exact limitation. Use an alternative only when it provides equivalent evidence. Never claim full review or successful validation when a check was not performed.
5. Mark the PR Ready for review only after implementation is complete and all available own checks have passed. **Ready is the handoff to external reviewers and external checks, not a debugging switch.** Never mark Ready merely to start, rerun or troubleshoot CI, code scanning or a review bot.
6. After Ready, allow configured external human reviews and required CI/code-scanning checks to run against the exact current PR head. Follow up on their results. A missing, skipped, failed or unavailable check is a blocker to report, not a reason to use external infrastructure for debugging. Do not treat results from an older head as current.
7. If an external review or required check identifies a finding that needs a code change, convert the PR back to Draft before editing. Fix the complete relevant set of findings, run the affected own checks again, then mark Ready for a fresh external human review and fresh checks. Never push new work while the PR is Ready.
8. Do not trigger CodeRabbit or another external review bot unless the owner explicitly authorizes that bot for that specific PR. In particular, do not bypass an owner-disabled CodeRabbit setting or use paid/on-demand review credits without explicit approval. A bot review is not a prerequisite unless the owner explicitly requires it.
9. Do not enable auto-merge or merge unless the owner explicitly approves that specific PR. Follow repository protections; never bypass or weaken them.
10. Work unrelated to an open PR goes in a separate Draft PR. Do not create duplicate PRs or move unfinished work to a new PR merely to avoid completing the current one.
11. Never rewrite or force-push shared branch history. If a defect is found after merge, fix it with a new corrective PR.

12. Allow at most two iterative fix rounds. If findings remain after the second, stop piecemeal pushes and perform a full re-analysis before deciding on a coherent correction or redesign. Do not mark the PR Ready while own-check findings remain.

## Findings

- Fix findings with a code change.
- Resolve a review thread only when the finding is fixed or shown to be wrong with evidence.
- Do not change repository settings or rulesets unless the owner explicitly asks.

## Language

- Code, commits, pull requests and labels in English.
- Communicate with the owner in Swedish, briefly, and report only what changed, what was verified and what remains blocked.
