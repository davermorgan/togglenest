# 0025. Sign-in emails go through SES, from the environment's domain

- Status: Accepted
- Date: 2026-12-20

## Context

Cognito sends the sign-up codes and password resets (ADR 0006). By default it uses its own sender: mail comes from `no-reply@verificationemail.com`, which looks like phishing next to Togglenest's name, and Cognito sends at most 50 a day for the whole pool. One busy afternoon of invites would use that up, and people couldn't sign up or reset their passwords.

Cognito can send through Amazon SES instead, from an address on a domain we own. SES needs the domain proved with DNS records, and a new AWS account starts in SES's sandbox: it sends only to addresses it has verified, at most 200 a day, until AWS grants production access on request.

## Decision

- **Each environment with a domain sends from it**, through SES in the environment's region: `Togglenest <no-reply@app.togglenest.com>` for prod, and `app.dev.togglenest.com` for dev. Each environment owns its identity, so neither depends on the other, and the hosted service's addresses stay as ADR 0015 has them.
- **Terraform makes the identity and its records** in a new `modules/email`: Easy DKIM's three CNAMEs, a MAIL FROM subdomain (`mail.<domain>`, an MX and SPF record) so SPF lines up with the From address, and DMARC at `p=quarantine`, as nothing else sends from these domains.
- **Cognito switches to SES only when `SES_EMAIL` is `true`**, set per environment once the account has production access. Until then it keeps its own sender, so sign-up works while the request is pending.
- **Bounces and complaints**: SES's account-level suppression list stops mail to addresses that bounced or complained. Nothing else handles them yet.
- Without a domain, as a self-hoster might run it, Cognito's own sender stays.

## Consequences

- Sign-in emails come from Togglenest's own domain, with DKIM, SPF and DMARC passing, and the 50-a-day cap goes.
- Production access is a request to AWS, answered by a person, usually within a day. It covers the whole account, both environments.
- SES costs $0.10 per 1,000 emails; at this size, a few pence a month.
- Marketing or product email isn't covered: this is for sign-in only. Anything else gets its own decision.
- The root domain's own mail (Email Routing for `hello@`) is untouched.
