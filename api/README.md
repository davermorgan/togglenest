# API specs

One OpenAPI 3.0.3 spec per service: the contract, written before the code (ADR 0002). Go servers and clients are generated with oapi-codegen, the web app's hooks with orval: run `task generate` after changing a spec. `pnpm lint:api` lints them with Redocly; CI also checks pull requests for breaking changes with oasdiff.

A breaking change made on purpose goes in `api/<service>/accepted-breaking-changes.txt`, one per line as oasdiff reports it (the method and path, then its message), under a comment saying why it's safe. The pull request that adds it is where it's reviewed. Remove lines once the change is released.

| Spec | Base path | What |
| --- | --- | --- |
| [identity](identity/openapi.yaml) | `/api/identity` | Accounts, joining, organisations, members, team invites, invite codes |
| [flags](flags/openapi.yaml) | `/api/flags` | Projects, flags, SDK keys, and OFREP evaluation |

## Conventions

- Paths are plural nouns in kebab case: `/projects/{projectId}/sdk-keys`. Properties are camelCase.
- IDs are UUIDv7. Flag keys are what apps ask for, so they're the flag's ID in paths.
- Lists return `{items, nextCursor}`; pass `cursor` for the next page and `limit` (1 to 100) for its size.
- Changes to a flag send its whole new state with the `version` it was based on; a stale version is `409 version_conflict`.
- Errors are Problem Details (RFC 9457), `application/problem+json`, with a stable `code` in snake case and a `type` of `/problems/<code in kebab case>`. Validation failures are `400 validation_failed` with `errors: [{field, message}]`.
- Something the caller may not see is a 404, as if it didn't exist.
- Management operations need a signed-in user (`bearerAuth`): the gateway checks the token and passes its `sub` as `X-User-Id` (ADR 0006).
- Operator operations, under `/operator/` and `/identity/invite-codes`, answer `403 not_operator` to anyone else, and `403 step_up_required` to an operator whose sign-in isn't strong enough (ADR 0029).
- OFREP operations (`/ofrep/v1/...`) take an SDK key instead (`X-API-Key` or `Authorization: Bearer`), and answer in OFREP's own shapes (ADR 0001, ADR 0007).
