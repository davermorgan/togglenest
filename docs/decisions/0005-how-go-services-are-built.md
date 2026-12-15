# 0005. How Go services are built, and how they call each other

- Status: Accepted
- Date: 2026-12-14

## Context

Services should look alike, so anyone who knows one knows the others, and calls between them should be as safe as calls from outside.

## Decision

- Layout: `cmd/<service>` (wiring), `internal/<domain>` (types, rules and a `Store` interface, with no HTTP or MongoDB in it), `internal/store` (MongoDB), `internal/httpapi` (handlers over the generated strict server), `internal/config`, `internal/api` (generated).
- Middleware, in order: telemetry, panic recovery, the caller (`libs/go/caller`), a body limit, then validation against the spec.
- The domain is tested with a fake store; HTTP and storage together with **integration tests** against a real MongoDB (testcontainers).
- IDs are UUIDv7; lists are paged with opaque cursors; changes use a `version` for optimistic concurrency.
- A service calls another **as the caller, through the gateway**, with the caller's own token (`libs/go/onbehalf`), using a client generated from the other service's spec. The flags service asks identity `GET /organisations/{id}/membership` this way, so it can only learn what the caller could.

## Consequences

- No service-to-service credentials to manage, and no back doors: identity's rules apply to every caller.
- Each such call is a network hop through the gateway; fine at this scale, and cacheable later.
