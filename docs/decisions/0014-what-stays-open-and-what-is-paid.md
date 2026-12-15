# 0014. What stays open source, and what may be paid for

- Status: Accepted
- Date: 2026-12-15

## Context

Togglenest is Apache-2.0 licensed (ADR 0013), and needs a way to pay for itself. The licence lets anyone host it, so income can't depend on being the only host. Projects that closed or relicensed features people already relied on lost trust and were forked, so it's better to say where the line is before there's anything to sell.

## Decision

- **What one team needs to use feature flags well is open source**, hosted or self-hosted: every flag type, environments, SDK keys, evaluation over OFREP, targeting rules, percentage rollouts, inviting members, the `owner` and `member` roles, and signing in to a deployment with any OpenID Connect provider (ADR 0006).
- **The hosted service may charge** for usage, hosting and support.
- **What larger organisations need to govern many teams may be paid for**: single sign-on and user provisioning for each organisation, audit logs, approvals for changes, and fine-grained roles.
- **Nothing released as open source moves behind payment later.**
- Any closed code lives outside this repository and uses Togglenest's public APIs or documented extension points. Everything in this repository stays Apache-2.0.

## Consequences

- Self-hosters and contributors know what they can rely on.
- Others can host the open source version and compete with the hosted service, which has to win on quality and on the paid features.
- A new feature has to be placed on one side of the line before it's built. If it's unclear, it's open.
- Paid features may need extension points in the open code, which take more design than building them in.
- Prices, plans and contributor terms aren't decided here.
