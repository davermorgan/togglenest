# 0021. The public site has its own releases

- Status: Moved to the `togglenest-site` repository ([0022](0022-the-public-site-has-its-own-repository.md))
- Date: 2026-12-17

## Context

ADR 0017 had the public site deploy whenever it changed on main. That made `togglenest.com` the only production deploy that a merge could change: everything else follows one rule, merging deploys dev and a release deploys prod (ADR 0012). But the site changes at different times from the app, so it shouldn't wait for, or force, an app release.

## Decision

- **Merging deploys dev; a release deploys production**, for the public site too. Merging to main no longer deploys the site.
- **The site and the app are released apart, told apart by tag.** An app release has a `v*` tag (`v1.2.0`) and deploys prod. A site release has a `site-*` tag (`site-2026-12-17`) and deploys `togglenest.com`. Each deploy workflow ignores the other's tags, and each GitHub environment accepts only its own (`prod`: `v*`, `site`: `site-*`).
- **Site releases aren't marked as the latest release**, so GitHub's latest release stays the app's, which is the one self-hosters want. `gh release create site-$(date +%F) --target main --latest=false --generate-notes` makes one.

This replaces ADR 0017's "it deploys from main when it changes". The rest of 0017 stands.

## Consequences

- Nothing reaches `togglenest.com` or the hosted service without someone deciding to release it.
- A typo fix on the site needs a site release, which is one command.
- The site still has no test copy online (ADR 0017): changes are checked in the pull request and with `task site` before releasing.
- The releases page lists both kinds; their tags and titles tell them apart.
