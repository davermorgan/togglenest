# 0019. Dev's web pages are behind a password

- Status: Accepted
- Date: 2026-12-17

## Context

Dev is on `app.dev.togglenest.com` (ADR 0015) and deploys every change on main (ADR 0012), with test data and unfinished features. It shouldn't be seen by the public or indexed by search engines. Sign-in already protects the data, but the web app's pages are open to anyone who finds the address.

The gate doesn't have to be strong. It's there to keep the public and crawlers out, not to stop attackers: the data behind it still needs a sign-in.

## Decision

- **Dev's web pages ask for a shared username and password** (HTTP basic auth) before anything else. The check is in the CloudFront Function the web app already runs on every page request (`modules/static-site/viewer-request.js`), so it costs nothing and adds no new service.
- **The username is `togglenest`**, and the password is the dev environment's `SITE_PASSWORD` secret. Dev's Terraform refuses to plan without it, so dev can't become public by accident. Prod has no password.
- **The API isn't behind it**, on `/api` or on `api.dev.togglenest.com`. It has its own sign-in and SDK keys, and the web app sends its own `Authorization` header on every API call, which the gate would otherwise refuse.

## Consequences

- Anyone opening dev, people and crawlers alike, gets the browser's sign-in prompt first. Browsers remember the password until they're closed.
- The password is in Terraform's state and in the CloudFront Function's code. Both are private, and it's only a gate, so that's acceptable. To change it, update the secret and deploy.
- Cognito's sign-in pages are on their own address, so they aren't behind the password. Making an account there still doesn't get anyone into Togglenest without an invite code (ADR 0006).
- Anything that tests dev's pages in a browser has to send the password. Anything that only uses the API doesn't.
