# 0007. Evaluation is authenticated with SDK keys, and open to browsers

- Status: Accepted
- Date: 2026-12-14

## Context

Apps evaluating flags aren't people signed in: they're servers and browsers holding a key. OFREP providers send a key as `X-API-Key` or `Authorization: Bearer`. Browser apps call from their own origins.

## Decision

- **SDK keys** belong to a project and one environment. The secret is `tn_` and 48 hex characters, shown **once** when made; Togglenest stores only its SHA-256 and a hint (its first 9 characters). Keys are revoked by deleting them.
- The gateway has **open paths**, `/api/flags/ofrep/` here, that need no user token. The flags service checks the SDK key itself, from either header.
- Open paths allow **CORS** from configured origins (`*` by default), with `ETag` exposed for polling.
- A key sees only its own environment's settings. Evaluation logs and metrics never include the evaluation context, which is the customer's users' data.

## Consequences

- SDK keys in browser code are public by nature: they only read flags, never change them.
- A leaked key is fixed by revoking it and making another; there's no rotation flow yet.
