# 0011. Testing and CI

- Status: Accepted
- Date: 2026-12-14

## Context

Contributors and the hosted service both need confidence that a change works, quickly and cheaply.

## Decision

- Go: unit tests for domains, integration tests for HTTP and storage against a real MongoDB (testcontainers), at least **80% statement coverage** per module (generated code, `cmd/` and test helpers excluded).
- Web: Vitest with MSW, at least **80% of lines and branches**; Playwright end to end on the Compose stack.
- **GitHub Actions** runs only what a change needs (`.github/scripts/ci-changes.sh`): Go modules, the web app and specs, end-to-end, Terraform. Actions are pinned to commit SHAs. Dependabot updates them weekly.
- CI fails if generated code is out of date with the specs.

## Consequences

- Integration and end-to-end tests need Docker.
- Coverage is a floor, not a goal.
