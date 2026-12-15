# 0002. Go services with RESTful APIs, spec first

- Status: Accepted
- Date: 2026-12-14

## Context

The service needs a backend language and an API style that the web app, apps evaluating flags, and self-hosters' own tools can all use. Contracts should be agreed before code is written.

## Decision

- Services are written in **Go**, with RESTful HTTP/JSON APIs.
- APIs are designed **spec first**: an OpenAPI 3.0.3 spec in `api/<service>/openapi.yaml`, changed before the code.
- Go server code is generated with **oapi-codegen** (strict server, standard library router, embedded spec); each service validates every request against its embedded spec with **kin-openapi**, so the limits in the spec are the ones enforced.
- The web app's clients are generated with **orval** (TanStack Query hooks).
- Specs are linted with **Redocly**; CI checks pull requests for breaking changes with **oasdiff**.
- Errors are **Problem Details** (RFC 9457) with a stable `code` that clients act on, except OFREP's (ADR 0001).

## Consequences

- One source of truth per API: Go and TypeScript types can't drift apart, and CI fails if generated code is stale.
- Every API change is reviewed as a spec change.
- Integration tests check every response against the spec (libs/go/servicetest).
