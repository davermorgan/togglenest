# 0022. The public site has its own private repository

- Status: Accepted
- Date: 2026-12-17

## Context

The public site, `togglenest.com`, lived in this repository (`apps/site`, `deploy/terraform/site`) beside the product (ADR 0016, ADR 0017). It's released on its own (ADR 0021), shares no code with the product (ADR 0016), and holds things that aren't for the open-source project: marketing copy in progress, and drafts of the hosted service's legal terms. People who run their own Togglenest don't want it.

## Decision

- **The site moves to a private repository, `togglenest-site`**, with its Terraform, its deploy workflow and its own small bootstrap for its deploy role. It starts from a single commit of the site as it was here; its history stays readable in this repository.
- **Its decisions go with it.** ADRs 0016, 0017 and 0021 are about the site alone and now live there; 0015, 0018 and 0020 are copied there too, as the site follows them. Here they stay as a record, with a note that they've moved.
- **Infrastructure carries on.** The site keeps its Terraform state in the same bucket under the same key, so nothing is rebuilt. Its deploy role trusts only the new repository's `site-*` tags and `main`, and can only change S3, CloudFront and certificates. This repository's `site` role and environment go.
- **This repository is the product**: the services, the web app, their infrastructure and their docs.

## Consequences

- The open-source repository is smaller, and contributors see only the product.
- The legal drafts stop being public from now on. They remain in this repository's history.
- Changing the site and the product together, such as a new feature and its guide, takes two pull requests.
- The site can't be checked by this repository's CI, and the other way round. Links from the site to the product's docs on GitHub can break without either noticing.
