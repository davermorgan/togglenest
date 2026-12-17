# 0017. The public site is on S3 and CloudFront, deployed on its own

- Status: Accepted. When it deploys is superseded by [0021](0021-releases-deploy-the-public-site.md), which gives it its own releases
- Date: 2026-12-15

## Context

The public site is static files (ADR 0016) for `togglenest.com` and `www.togglenest.com` (ADR 0015). It changes at different times from the product, and people who run their own Togglenest don't want it.

## Decision

- **S3 and CloudFront**, like the web app (ADR 0009), in a Terraform root of its own, `deploy/terraform/site`, with its own state.
- **`www` redirects to `togglenest.com`**, so each page has one address.
- It deploys from **main** when it changes, not with releases: fixing a typo in the FAQs shouldn't need one. A GitHub environment called `site` holds its settings.
- A strict content security policy allows no scripts.
- A page with `draft: true` shows a banner, and **the deploy fails while there are any**.

## Consequences

- The site and the product can't break each other's deploys.
- There's no test copy online: changes are checked in the pull request and with `task site`.
- Adding analytics or anything else with a script means changing the policy, and the privacy page.
