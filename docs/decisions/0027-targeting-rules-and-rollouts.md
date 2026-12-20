# 0027. Targeting rules and percentage rollouts

- Status: Proposed
- Date: 2026-12-20

## Context

A flag is on or off in each environment, and when it's on everyone gets the same variant (ADR 0001, reason `STATIC`). The evaluation context arrives with every request but isn't used. That's enough to hide a feature until it's ready, but not to hatch it gradually: for the team first, then a tenth of users, then everyone. That's what people expect a flag service to do, and OFREP already has the reasons for it: `TARGETING_MATCH` and `SPLIT`.

The context is the customer's users' data: ADR 0007 keeps it out of logs and metrics, and nothing stores it.

## Decision

### What an environment's setting holds

- **On or off**, as now. Off still answers `DISABLED` with no value, whatever the rules say.
- **Rules**, in order, at most 25. Each has **conditions**, all of which must match, and what it **serves**.
- **A default serve**, for everyone no rule matched. Today's `variant` becomes this.
- **A serve** is one variant, or a **rollout**: weights for some of the flag's variants, in tenths of a percent, adding up to 100%.

### Conditions

- A condition is an **attribute** of the context, an **operator** and **values**. `targetingKey` is an attribute like any other.
- Operators, to start:
  - `in` and `notIn`: the attribute equals one of the values (strings, numbers or booleans).
  - `startsWith`, `endsWith` and `contains`: strings only.
  - `lessThan`, `lessThanOrEqual`, `greaterThan` and `greaterThanOrEqual`: numbers only.
- At most 10 conditions in a rule and 100 values in a condition, so a setting stays small and evaluation stays fast.
- An attribute that's missing, or of the wrong type for its operator, doesn't match. That isn't an error: the next rule gets its turn. `notIn` doesn't match a missing attribute either, so "everyone except" needs the attribute present.
- No regular expressions, no version comparisons, no reusable segments and no rules that depend on other flags yet. Each can come later in its own decision.

### Evaluation

1. Off: `DISABLED`, no value.
2. The first rule whose conditions all match serves. One variant answers `TARGETING_MATCH`; a rollout answers `SPLIT`.
3. No rule matched: the default serve. One variant answers `STATIC` when the setting has no rules, as now, and `DEFAULT` when it has rules and none matched; a rollout answers `SPLIT`.

### Rollouts

- Each evaluation is put in one of 1,000 buckets by hashing the flag's key, the flag's **salt** and the context's `targetingKey`, with SHA-256. The weights split the buckets between variants in the order they're listed. The same user gets the same variant every time, on every server, with no state kept.
- Each flag gets a random salt when it's made, so users don't land in the same bucket for every flag; flags made before this get theirs when next saved. Changing the salt reshuffles everyone; the API doesn't offer that yet.
- Raising one variant's weight only moves users into it: with `on` listed first, users in 10% are still in 20%.
- A rollout with no `targetingKey` in the context answers OFREP's `TARGETING_KEY_MISSING` error, so the SDK uses the default in the app's code. A user without a key can't be kept in a stable bucket, and a random answer on each poll would be worse.

### Privacy

- The context is used in memory to evaluate, then dropped: never stored, logged, traced or counted (ADR 0007 stands). Metrics may count evaluations by reason, but not by attribute or value.
- Rules hold values people type in, which can be their users' IDs or email addresses. They're stored with the flag, can be read by anyone in the project, and are deleted with it. The web app says so where rules are edited.

### API and web app

- The flags API's spec changes first (ADR 0002): the setting gains `rules` and `rollout`, and `variant` keeps its meaning as the default serve, so today's clients and flags keep working unchanged. A setting can't save if it names a variant the flag doesn't have, or its weights don't add up to 100%. The evaluation reasons gain OpenFeature's `DEFAULT`.
- The web app edits rules and rollouts per environment. Hatching a flag for everyone stays one switch: the egg and chick (ADR 0018). Rules sit behind it, for when you need them.

## Consequences

- Flags can hatch for a team, a list of customers or a share of users, with the providers apps already use, and no change for apps that don't send a context.
- Bulk answers now depend on the context, so two users polling get different ETags. The ETag is already a hash of the answers, so this needs no change, but browsers polling with a changing context won't get `304`s.
- Evaluation does more work per flag: at most 25 rules of 10 conditions. Still microseconds; flags still come from the database per request.
- A setting can now hold customer data, so exporting or copying flags later needs the same care as the rest of a customer's data.
- Segments, version comparisons, scheduled changes and prerequisites are left for later decisions.
