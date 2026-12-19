# 0025. Security scanning: static analysis in CI, ZAP against the hosted service, and Aikido to try

- Status: Proposed
- Date: 2026-12-19

## Context

Dependabot, secret scanning and push protection are on, but nothing looked for vulnerabilities in the code, misconfigured infrastructure or weaknesses in the hosted service. Togglenest is open source and hosted: anyone can read the code looking for a way in, and self-hosters run it too.

The owner's other projects, the public site (togglenest-site) and DoesCook, need the same, and the answer should be the same for all three. The options considered:

- **An application security platform such as Ox Security** covers all of it in one place, ranking findings by whether they're reachable and exploitable. It has no published price; reported purchases are about $17k–62k a year, built for many repositories and developers.
- **GitHub's own scanning**: CodeQL and secret scanning are free for public repositories, so this one can have them at no cost. The private ones (togglenest-site, DoesCook) would need GitHub Code Security and Secret Protection, sold per committer to organisations only.
- **Free and open-source scanners in CI**, each good at one thing, plus a free tier of a hosted platform to bring the findings together.

## Decision

All three steps at once.

### 1. Static analysis

| What | Tool | When it fails |
| --- | --- | --- |
| Code | **CodeQL**, GitHub's default setup | Findings show in the Security tab and on pull requests |
| Code | **Semgrep** (`.github/scripts/semgrep.sh`, `.semgrepignore`) | A finding the change adds |
| Secrets | **gitleaks** (`.github/scripts/gitleaks.sh`, `.gitleaks.toml`), alongside GitHub's secret scanning | A secret in a commit the change adds; weekly, anywhere in the history |
| Go dependencies and the standard library | **govulncheck**, in `go-check.sh` | A known vulnerability the module's code actually reaches |
| JavaScript dependencies | **pnpm audit** (`--prod`, high and critical) | Weekly only: Dependabot opens the fixes, and an advisory with no fix shouldn't block every pull request |
| Terraform | **Checkov** (`.checkov.yaml`) | A finding not in `deploy/terraform/.checkov.baseline` |

- **CI's Security job** runs gitleaks and Semgrep on every change, comparing with the base so that only what the change adds can fail it. It's a required check in main's ruleset. govulncheck runs in the Go job for the modules that changed, and Checkov in the Terraform job.
- **Semgrep uses its free platform when `SEMGREP_APP_TOKEN` is set**: `semgrep ci`, with its rules, a dashboard and diff-aware pull request scans. Pull requests from forks and Dependabot get no secrets, so they run the community rule packs for Go, TypeScript, React and GitHub Actions instead.
- **Checkov's checks that go against a recorded decision are skipped** in `.checkov.yaml`, each with why: Lambdas in a VPC, customer-managed KMS keys, a WAF and cross-region replication (all cost, against [ADR 0009](0009-aws-serverless-terraform.md)'s near-zero cost at rest), X-Ray (we use OpenTelemetry, [ADR 0010](0010-telemetry-opentelemetry.md)), and a few that don't apply. **The other 15 findings when this was added are in the baseline**, among them that **the web app's CloudFront distributions have no response headers policy**, so it sends no CSP, HSTS or frame options. Each one is fixed, or skipped with a reason, and taken out of the baseline.
- **Weekly, `security.yml` runs everything in full.** CodeQL runs weekly in its default setup too.
- The pre-commit hook runs gitleaks if it's installed.

### 2. Dynamic scans with OWASP ZAP

`.github/scripts/zap.sh` runs ZAP's packaged scans in Docker. Rules are in `.zap/`: FAIL fails the scan, WARN reports it; any high-risk alert fails it too. Reports are uploaded as an artifact, and summarised on the run.

- **After each deploy of dev, a passive baseline scan of the web app** (`app.dev.togglenest.com`), with dev's password ([ADR 0019](0019-dev-is-behind-a-password.md)). It spiders for two minutes and attacks nothing. The security headers are WARN for now, since there aren't any; once the response headers policy is added they become FAIL rules.
- **Weekly, an active scan of dev's API** (`api.dev.togglenest.com`, [ADR 0015](0015-addresses-of-the-hosted-service.md)) from the flags and identity specs, throttled to about ten requests a second. It doesn't sign in: there are no test users, so it checks what anyone can reach, and that everything else turns them away. Signing in, with a test account and an SDK key, is the next step.
- **Weekly, a passive baseline scan of prod's web app.**
- **Never an active scan of prod.** An active scan creates, changes and deletes things.

### 3. Aikido Security's free tier, to try

Aikido brings code, dependency, secret, infrastructure and cloud findings, and monitoring of the live sites, into one place, which is what an Ox-like platform is for. Its free tier is connected by hand, with its GitHub app on the three repositories and the domains as targets. After a month: keep it on the free tier, pay for it if it earns it, or drop it. The CI scans stand either way.

## Consequences

- The repository is public, so Actions minutes cost nothing; the weekly run is about half an hour.
- Findings that were there before don't block pull requests: they're for the weekly run, which fails until they're dealt with, and GitHub emails that.
- The first full scans will have findings to triage, in #24. The missing security headers are the first.
- Self-hosters get the same checks on the code they run; the dynamic scans are of our hosted service only.
- Tool versions are pinned in the scripts and workflows (gitleaks checked against its checksum). Dependabot doesn't update them; they're bumped by hand.
- togglenest-site copies this decision, without the Go, API or CodeQL parts. DoesCook records the same in its ADR 0069.
