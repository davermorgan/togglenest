# Architecture overview

```
                 browser (admin)                      apps with an OFREP provider
                      │  OIDC token                         │  SDK key
                      ▼                                     ▼
        ┌──────────── /api on the web app's origin (CloudFront) ───────────┐
        │                 gateway: API Gateway, or gateway/ locally          │
        │   /api/identity/*  token → X-User-Id     /api/flags/ofrep/*  open  │
        │   /api/flags/*     token → X-User-Id     (CORS for browsers)       │
        └──────────┬──────────────────────────────────────┬─────────────────┘
                   ▼                                      ▼
            identity service  ◄── membership, as the caller ── flags service
                   │                                      │
             MongoDB: identity                     MongoDB: flags
```

- **identity** (`services/identity`): accounts, joining with an invite code, organisations and memberships, invite codes, operators (ADR 0006), inviting teammates (ADR 0028), and what the admin console needs: finding accounts and organisations, suspending and removing them (ADR 0030), notices in the web app (ADR 0033), what's running and links to the tools that watch it (ADR 0034), and the record of what operators did (ADR 0029). To remove an organisation it asks flags to delete its part first, through the gateway, as the operator.
- **flags** (`services/flags`): projects with their environments (development and production), flags with variants and per-environment settings, SDK keys, and OFREP evaluation (ADR 0001, ADR 0007). It counts evaluation requests in memory and saves them every 30 seconds or so (ADR 0031). It holds organisations to their limits, and SDK keys to their rate (ADR 0032). Before acting for a signed-in user it asks identity whether they're in the project's organisation, through the gateway, with their own token (ADR 0005).
- **gateway**: checks OpenID Connect tokens, sets `X-User-Id` from `sub` and `X-Auth-Acr` from `acr`, leaves OFREP's paths open, and routes by the first path segment (ADR 0004).
- **web** (`apps/web`): the admin app (ADR 0008).
- The public site, `togglenest.com`, is in its own private repository, `togglenest-site` (ADR 0022).

## A request, end to end

Turning a flag on in production:

1. The web app sends `PUT /api/flags/projects/{id}/flags/new-checkout` with the user's token and the flag's whole new state, based on version 3.
2. The gateway checks the token, sets `X-User-Id`, strips `/api`, and sends it to flags.
3. flags validates the request against its spec, loads the project, and asks identity `GET /identity/organisations/{org}/membership` as the user. A 404 there means the project is a 404 here, and a suspended account or organisation is a 403 (ADR 0030).
4. flags checks the change (every environment set, variants exist), saves it if the flag is still at version 3, and answers with version 4.

An app evaluating it:

1. The OFREP provider sends `POST /api/flags/ofrep/v1/evaluate/flags/new-checkout` with `X-API-Key: tn_...`.
2. The gateway passes it on without a token check.
3. flags hashes the key, finds its project and environment, and answers `{key, value: true, variant: "on", reason: "STATIC"}`.

## Where it runs

Locally, Docker Compose (ADR 0004). On AWS, Lambda behind API Gateway, the web app on S3 and CloudFront, MongoDB Atlas, built with Terraform (ADR 0009). The hosted service's web app is on `app.togglenest.com`, and apps evaluate flags at `api.togglenest.com`, which goes to the same API; `togglenest.com` is for the public site (ADR 0015).
