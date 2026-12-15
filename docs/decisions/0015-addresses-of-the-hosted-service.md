# 0015. Separate addresses for the public site, the web app and the API

- Status: Accepted
- Date: 2026-12-15

## Context

The hosted service needs a public site (FAQs, documentation and so on) as well as the web app. They change at different times and suit different tools. Customers put the API's address in their own code, so it's hard to change once they have.

## Decision

- **`togglenest.com`** and **`www.togglenest.com`** are the public site. It's separate from the web app and isn't built yet.
- **`app.togglenest.com`** is the web app, with the API on `/api` of the same origin for its own use (ADR 0004).
- **`api.togglenest.com`** is the address for apps: an OFREP provider's base URL is `https://api.togglenest.com/flags`. It's a CloudFront distribution in front of the same API Gateway, which adds the `/api` prefix.
- Dev uses `app.dev.togglenest.com` and `api.dev.togglenest.com`.
- Both are settings (`DOMAIN_NAME`, `API_DOMAIN_NAME`). A self-hosted deployment can leave out the API's address and use `/api/flags` on the web app's.

## Consequences

- The public site can be built, hosted and deployed without touching the product.
- Evaluation can move or scale separately later without customers changing their code.
- The management API also answers on the API's address, with the same token checks.
- One more CloudFront distribution and DNS record per environment.
