# 0031. Counting evaluations

- Status: Accepted
- Date: 2026-12-27

## Context

Operators need to know whose apps ask for flags most, to plan for them and to spot misuse, and owners need to know whether an SDK key is still in use (#36). Evaluating is the busiest thing Togglenest does and shouldn't wait for a count, or write to the database each time, on Lambda least of all.

## Decision

- **Count requests, not flags**: per SDK key, per day in UTC, how many were for one flag, for all of them, and of those how many were answered `304`. A request counts once its key is accepted, whatever the answer, because that's what it costs.
- **In memory, saved about every 30 seconds.** Each running copy of flags adds up its own counts. The first request after 30 seconds saves them all in two bulk writes, alongside answering and not before. That's at most two writes per copy every 30 seconds, however busy it is. If they fail, the counts are kept and tried again.
- **Before stopping**, they're saved too. Lambda allows half a second for that.
- **One document per key per day** in `evaluationCounts`, kept for 400 days, so a month can be compared with the same one a year before. `lastUsedAt` is on the key itself.
- **Not from metrics** (ADR 0010): telemetry is optional, sampled by some, and kept for less time, and an SDK key's ID in a metric's attributes would make a series for each one.
- **Only numbers.** Nothing of the evaluation context, the flags asked for, or their values (ADR 0007).
- Operators see the top 20 organisations or projects over up to 90 days: `GET /flags/operator/evaluations`. Removing an organisation removes its counts.

## Consequences

- Counts are close, not exact: up to 30 seconds' worth is lost if a copy is killed, and a write that times out after it worked is counted twice. **They aren't good enough to bill from** without another decision.
- "Last used" can be a minute or so behind.
- One request in each 30 seconds per copy waits for the writes if they take longer than its own answer, up to two seconds if the database is struggling.
- Requests that API Gateway throttles (ADR 0009) never reach flags, so they aren't counted here. CloudWatch has them, and the limits in #37 can count their own.
