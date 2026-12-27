# 0034. What's running, and links to the tools that watch it

- Status: Accepted
- Date: 2026-12-27

## Context

Operators need to see what's deployed and whether it's well, and get to its logs, alarms and database quickly (#40). Those tools have sign-ins of their own, and self-hosters use different ones.

## Decision

- **Each service answers for itself**, at `/operator/deployment`: its version and commit, whether it sends telemetry, and whether its database answers within two seconds. The console asks both and says if one doesn't answer.
- **For operators only.** There's no public health check: versions help an attacker, and Lambda and the alarms (ADR 0023) don't need one.
- **The version comes from the environment**, as `TOGGLENEST_VERSION`, `TOGGLENEST_COMMIT` and `TOGGLENEST_ENVIRONMENT`, not the binary. Builds stay reproducible, so Terraform still replaces a Lambda's code only when it changed.
- **Settings, never secrets.** The console shows sign-up, limits, the issuer, and the address apps use.
- **Links are configuration**: `IDENTITY_LINKS`, one a line, a name and then a URL. None by default. The console shows them as they are, in a new tab, and they never have a sign-in in them.
- **On AWS, Terraform makes the links** for its own environment: alarms, each service's logs, Atlas, the user pool, budgets, and the repository's deploys and security scans. Others, such as Grafana, are added with the `CONSOLE_LINKS` variable of the GitHub environment.

## Consequences

- Every deploy changes both Lambdas' settings, for the commit, so each starts afresh once.
- If identity or its database is down, nobody can be checked as an operator, so the console can't open. The alarms are what tells you then.
- AWS's console addresses aren't a promise: if one changes, its link needs changing in Terraform.
