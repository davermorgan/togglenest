# Repository settings

The repository is public: anyone can read it, fork it and open a pull request, but only maintainers can push. These are the settings on GitHub that keep it that way. They aren't in code, except the branch ruleset, so set them by hand and keep this page up to date.

## Protect main

Settings → Rules → Rulesets → New ruleset → **Import a ruleset**, and choose [`.github/rulesets/main.json`](../../.github/rulesets/main.json). On the default branch it:

- requires a pull request, with every review thread resolved and stale approvals dismissed on a new push (0 approvals, so a sole maintainer can merge their own);
- requires CI's checks to pass: `Changes`, `Conventional Commits`, `Web app and API specs`, `End to end`, `Go` and `Terraform`, from GitHub Actions only. A job that skips itself because its files didn't change counts as passing;
- allows merge commits only;
- blocks force pushes and deletion.

Nobody can bypass it. To allow an emergency way round, add **Repository admin** to its bypass list. When CI's job names change, change the ruleset and this file together.

## Actions

Settings → Actions → General:

- **Fork pull request workflows from outside collaborators**: Require approval for all external contributors. Nothing from a fork runs until a maintainer has read it.
- **Workflow permissions**: Read repository contents and packages permissions. Leave "Allow GitHub Actions to create and approve pull requests" off.

Workflows that run for pull requests use `pull_request`, never `pull_request_target`, so a fork's code never runs with secrets.

## Environments

Settings → Environments:

- **prod**: required reviewer: a maintainer. Deployment branches and tags: `main` and `v*` tags.
- **dev**: deployment branches: `main`.
- **site**: deployment branches and tags: `main` and `site-*` tags (ADR 0021). Only if you host the public site (ADR 0017).

Their secrets (Atlas, Cloudflare) and the AWS role live here, not in repository secrets (see [infrastructure](infrastructure.md)).

## Security

Settings → Advanced Security:

- Dependabot alerts and security updates: on.
- Secret scanning and push protection: on.
- Private vulnerability reporting: on (see [SECURITY.md](../../SECURITY.md)).
- Code scanning, CodeQL default setup: on.

## General

Settings → General:

- **Pull requests**: allow merge commits only, and **Automatically delete head branches**.
- **Features**: Wiki off (a public repository's wiki is editable by anyone); Issues on.
