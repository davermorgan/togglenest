# 0029. The admin console

- Status: Accepted
- Date: 2026-12-27

## Context

Operators (`IDENTITY_OPERATORS`, ADR 0006) run a deployment, but all they can do in the web app is make invite codes. Looking up an account, dealing with abuse or revoking a leaked key means going into the database. #29 lists what a console should cover. Self-hosters run the same code with their own sign-in provider, so nothing here can assume Cognito, AWS or Grafana (ADR 0014).

## Decision

### Where it lives

- **`/admin` in `apps/web`**, loaded only when it's opened, and linked only for operators. A self-hoster still deploys one app. Hiding it isn't what protects it: the APIs check every request.
- The invite codes page moves into it.

### Who's an operator

- **Configuration only**: `IDENTITY_OPERATORS`, as now. Nobody can lock a deployment out of its own console, and nobody can make themselves an operator through a bug in it. Adding operators in the console can come later, in its own decision, if a deployment has more than a few.
- **Other services ask identity**, as the caller (ADR 0005): `GET /identity/operator` answers 204, or `403 not_operator`. A role in the token would need each provider set up to add it. The answer isn't cached: operators are few and their requests are rare.

### How strongly they sign in

- **`IDENTITY_OPERATOR_ACR`**, optional: the `acr` values a token must have for operator operations. When it's set and the token falls short, the answer is `403 step_up_required` with the values, and the console signs in again asking for them (`acr_values`). When it's empty, any sign-in will do.
- The gateway passes the token's `acr` on as `X-Auth-Acr`, removing any the client sent, as it does with `X-User-Id`. Services still never read tokens.
- The hosted service sets it once its Cognito setup has a second factor that shows up in `acr`. Until then it stays empty.

### The API

- Operator operations are under **`/operator/...`** in each service's own spec: `/identity/operator/accounts`, `/flags/operator/sdk-keys`. `/identity/invite-codes` stays where it is, so nothing breaks.
- Not an operator is `403 not_operator`, as invite codes already answer.
- The console calls each service itself. The gateway doesn't combine answers (ADR 0004), and no service reads another's database.

### The record of what operators did

- Each service keeps its own **`operatorActions`**, written in the same transaction as the change: who, what they did, to what, when, and, for anything that affects someone, a reason they type. There's no operation to change or delete one.
- Kept for **one year**, then deleted by a TTL index.
- Looking something up isn't recorded; changing something is.
- Never evaluation contexts, flag values or SDK secrets (ADR 0007).
- It's part of running a deployment, so it's open source. Audit logs for an organisation's own admins are separate, and may be paid for (ADR 0014).

### Order

1. The console, the operator check and the record (#31).
2. Finding accounts (#32) and organisations (#33), then invite codes and who joined (#35).
3. Suspending and removing accounts and organisations (#34), and finding a leaked key (#38): the ones that change what customers' apps get, so the console says so first.
4. Counting evaluations (#36), limits (#37), notices (#39) and the deployment's health (#40).

## Consequences

- Changing who's an operator means changing configuration and redeploying.
- Every operator request to flags makes one more call to identity.
- A stolen operator session can do a lot until `IDENTITY_OPERATOR_ACR` is set, so the hosted service should set it before #34 ships.
- Each service has its own list of actions, so the console shows them per service rather than as one timeline.
