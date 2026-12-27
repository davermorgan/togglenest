# 0032. Limits on what an organisation can have

- Status: Accepted
- Date: 2026-12-27

## Context

One organisation shouldn't be able to run up the hosted service's costs or crowd out the others (#37). API Gateway's throttling (ADR 0009) caps the whole service, so without anything else one busy app can use it all.

## Decision

- **Four limits**: projects in an organisation, flags in a project, SDK keys in a project, and evaluation requests a second with an SDK key.
- **Defaults come from configuration** (`FLAGS_MAX_PROJECTS`, `FLAGS_MAX_FLAGS`, `FLAGS_MAX_SDK_KEYS`, `FLAGS_MAX_REQUESTS_PER_SECOND`). There are none when unset, so self-hosters aren't limited. The hosted beta has **10 projects, 200 flags, 10 SDK keys and 10 requests a second**.
- **Operators can give an organisation its own**, for any of the four, with a reason that's recorded.
- **Making one too many** is `409 limit_reached`, and its title says what the limit is. Lowering a limit removes nothing. Keys an operator revoked don't count.
- **Evaluating too fast** is `429` with `Retry-After`, as OFREP says (ADR 0001). OpenFeature's providers wait, and apps carry on with the flags they last had or the defaults in their code. A key can save up 10 seconds' worth, so a burst after a quiet spell is fine.
- **The rate is kept in memory by each running copy of flags.** A shared count would need a write to the database for each request, which ADR 0031 set out to avoid. With several copies running, a key can get up to that many times its rate, so the limit slows a runaway app down rather than measuring it exactly. API Gateway's throttling is still the hard cap.
- A key's rate is asked for once a minute, alongside a request, so evaluating never waits for it. The first requests use the deployment's.
- Refused requests are counted apart (ADR 0031), and shown in the console's Usage section.

## Consequences

- Two things made at the same moment can take an organisation one over. That's fine: these limits keep things reasonable.
- An organisation's new rate takes up to a minute to apply.
- The default rate, times its 10 seconds, should stay within API Gateway's burst (100 on the hosted service), or that's what an app meets first.
- Limits are part of running a deployment, so they're open source. Plans built on them aren't in this repository (ADR 0014).
