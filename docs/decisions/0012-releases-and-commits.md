# 0012. Conventional Commits, and releases deploy prod

- Status: Accepted
- Date: 2026-12-14

## Context

Self-hosters need to know what changed between versions; the hosted service needs a clear moment to deploy.

## Decision

- Commit messages follow **Conventional Commits** (`feat:`, `fix:`, `docs:`...), checked by a local hook (`.githooks`, enable with `git config core.hooksPath .githooks`) and on pull requests.
- `main` is always releasable, and deploys **dev** on every push.
- A **GitHub release** (semantic version, notes from the commits) deploys **prod**.

## Consequences

- Breaking changes are visible in commit messages and release notes.
- Deploying prod is a deliberate step.
