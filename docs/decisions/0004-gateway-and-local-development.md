# 0004. A gateway at the edge, and local development with Docker Compose

- Status: Accepted
- Date: 2026-12-14

## Context

Services shouldn't each check tokens or know the outside URL layout. Developers need to run the whole thing on their machine, beside other projects, without an AWS account.

## Decision

- Clients reach the API on **`/api/<service>/`** of the web app's own origin. A **gateway** checks the caller's token, sets **`X-User-Id`** to its `sub` (ADR 0006), drops any `X-User-Id` a client sent, strips `/api`, and routes to the service.
- On AWS the gateway is API Gateway (ADR 0009). Locally it's a small Go program in `gateway/`, configured by environment variables (`ROUTES`, `OPEN`, `CORS_ORIGINS`, `OIDC_*`).
- Configuration is **environment variables only**, so the same build runs in Compose and on Lambda. Each service has a `.env.example`.
- **Docker Compose** (`deploy/compose`) runs MongoDB, **mock-oidc** as the sign-in provider, the gateway, and, in the `all` profile, the services. Run a service from your IDE instead with `task identity` or `task flags`.
- Local ports avoid the usual defaults, so Togglenest runs beside the apps that use it: gateway 8180, identity 8181, flags 8182, mock-oidc 8190, MongoDB 27018, web 5180, Grafana 3010.
- **Task** (`Taskfile.yml`) runs everything: `task up`, `task dev`, `task test`, `task generate`.

## Consequences

- Services trust `X-User-Id` and must only be reachable through a gateway.
- The local gateway has to keep doing what API Gateway does; its tests and the end-to-end tests cover that.
