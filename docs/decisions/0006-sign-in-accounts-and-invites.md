# 0006. Sign-in with any OpenID Connect provider; accounts, organisations and invite codes

- Status: Accepted
- Date: 2026-12-14

## Context

Togglenest is offered as a hosted service and as code people run themselves. The hosted service starts as a private beta, so joining has to be by invitation. Self-hosters will have their own sign-in provider.

## Decision

- Sign-in is **standard OpenID Connect** (authorization code with PKCE). The hosted service uses Amazon Cognito; locally it's mock-oidc; a self-hosted deployment can use any provider.
- The caller is the token's **`sub`**, an opaque string, passed to services as `X-User-Id`. Nothing assumes it's a UUID.
- Signing in isn't joining. The identity service keeps **accounts**: joining (`POST /me`) makes the caller's account and **an organisation they own**. Organisations own projects, so a team can share them; inviting more members comes later.
- While `IDENTITY_SIGN_UP=invite`, joining takes an **invite code**: 12 characters from an unambiguous alphabet, shown as `ABCD-EFGH-JKMN`, used once, expiring after 1 to 90 days (14 by default). `open` lets anyone join.
- **Operators**, listed by `sub` in `IDENTITY_OPERATORS`, run the deployment: they join without a code and make invite codes.

## Consequences

- No user records are copied from the sign-in provider; changing provider only means mapping `sub`s.
- Sign-in accounts can exist without a Togglenest account; the web app sends them to the join page.
