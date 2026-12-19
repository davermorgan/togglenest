# Togglenest

Open-source OpenFeature flag service, hosted and self-hosted. Start with README.md, docs/architecture/overview.md and docs/decisions/README.md.

## Rules

- **Spec first.** API changes start in `api/<service>/openapi.yaml`; then `task generate`. Never edit generated code (`internal/api/`, `apps/web/src/api/generated/`).
- **Decisions are recorded.** Significant choices get an ADR in docs/decisions (copy 0000-template.md). Code comments cite ADRs by number.
- **Services own their data.** A service never reads another's database; it calls its API as the caller (libs/go/onbehalf, ADR 0005).
- **libs/go has no domain logic.**
- **OFREP answers in OFREP's shapes**, not Problem Details (ADR 0001). Never log the evaluation context or SDK secrets (ADR 0007).
- **Tests:** at least 80% coverage per Go module (`task test:go`) and for the web app (lines and branches). Integration tests use a real MongoDB through testcontainers.
- **Security scans** (ADR 0025): CodeQL, Semgrep, gitleaks, govulncheck and Checkov; only what a change adds fails CI. Fix findings or accept them with a reason (`.checkov.yaml`, `.gitleaks.toml`, `.zap/`); never run an active scan against prod.
- **Commits:** Conventional Commits. Commit or push only when asked.
- British English in docs and UI text.

## Commands

```sh
task up            # MongoDB, mock-oidc, gateway (http://localhost:8180)
task up:all        # plus the services in Docker
task identity      # run a service from source (also: task flags)
task web           # web app on http://localhost:5180
task test          # everything; Go tests need Docker
task generate      # regenerate Go and TypeScript from the specs
task lint
```
