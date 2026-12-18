# 0016. The public site is static pages built with Astro

- Status: Moved to the `togglenest-site` repository ([0022](0022-the-public-site-has-its-own-repository.md))
- Date: 2026-12-15

## Context

`togglenest.com` needs a home page, guides and FAQs (ADR 0015). They're mostly text, should load fast and be easy for search engines to read, and should be easy to change in a pull request. The web app is a single-page app behind a sign-in, which suits none of that.

## Decision

- The site is **Astro** in `apps/site`, built to static files. It has no server and sends no JavaScript to the browser.
- Guides and FAQs are **Markdown** in `src/pages`. Other pages are Astro components with plain CSS.
- It shares the web app's colours, body font and icon, but no code, so either can change without the other.
- Tests check the built pages: titles, descriptions, headings and links within the site. Code samples are tried against a running Togglenest by hand when they change.

## Consequences

- Contributors can fix documentation by editing Markdown.
- Anything interactive has to be done in CSS, or is a reason to revisit this.
- Where it's hosted isn't decided here: any static host will do.
