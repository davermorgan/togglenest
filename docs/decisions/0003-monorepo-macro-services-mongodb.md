# 0003. One monorepo, macro services, a MongoDB database each

- Status: Accepted
- Date: 2026-12-14

## Context

Togglenest has two clear domains: who people are and which organisations they're in, and the flags themselves. It's built and run by a small team, and self-hosters need something they can understand and deploy.

## Decision

- **One monorepo**: specs, services, the gateway, the web app, infrastructure and docs together.
- **Macro services**, split by domain, not micro services: `identity` (accounts, organisations, memberships, invite codes, operators) and `flags` (projects, environments, flags, SDK keys, evaluation).
- **A database per service**, in **MongoDB**: each service has its own database and nothing else reads it. A service asks another over its API (ADR 0005).
- Locally MongoDB is a single-node replica set, so transactions work as they do on Atlas.
- Shared Go code lives in `libs/go`, with **no domain logic**: telemetry, the caller's identity, the Lambda adapter, calls on someone's behalf, and test helpers.

## Consequences

- A change across spec, service and web app is one pull request.
- Services can be deployed and scaled separately, but there are only two to run.
- Data that crosses domains (who may see a project) needs a call between services, not a join.
