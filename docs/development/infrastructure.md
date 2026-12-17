# Infrastructure

The hosted service runs on AWS (ADR 0009). The same Terraform works in your own account.

## What's made

For each environment (`deploy/terraform/envs/dev`, `envs/prod`, both using `modules/environment`):

- a Cognito user pool and the web app's client (`modules/user-pool`)
- a Lambda per service (`modules/service-lambda`), each signing in to Atlas with its IAM role
- an API Gateway HTTP API with a JWT authorizer, and open routes for OFREP (`modules/http-api`)
- an S3 bucket and CloudFront distribution for the web app, with `/api/*` going to the API (`modules/static-site`)
- an Atlas project with a free M0 cluster (`modules/mongodb-atlas`)
- with a domain: an ACM certificate and DNS records in Cloudflare (`modules/certificate`), and optionally the API's own address for apps (`modules/api-domain`)

## Setting up

1. **Bootstrap**, once per AWS account, with your own credentials:

   ```sh
   terraform -chdir=deploy/terraform/bootstrap init
   terraform -chdir=deploy/terraform/bootstrap apply -var 'github_repository=<repository>'
   ```

   It makes the state bucket and a deploy role per GitHub environment. Add `-var 'environments=["dev","prod","site"]'` if you'll host the public site too.

   `<repository>` must match the start of the `sub` in GitHub's tokens. Repositories made since July 2026 use owner and repository IDs, such as `octo-org@123456/octo-repo@456789`; older ones use `owner/repo`. `gh api repos/<owner>/<repo>/actions/oidc/customization/sub` shows yours as `sub_claim_prefix`, after `repo:`. With the wrong one, deploys fail when they try to take the role.

   Its state stays on your machine (`bootstrap/terraform.tfstate`, which git ignores). Keep a copy somewhere private: you'll need it to change the roles.

2. **Atlas**: make an organisation, and note its ID (24 hex characters, in Organization Settings). There, turn off **Require IP Access List for the Atlas Administration API**: GitHub's runners have no fixed address. Then make a service account with Organization Owner, and keep its client ID and secret. Its secret expires (365 days at most), so note when.

   Each environment's cluster is in Ireland (`EU_WEST_1`), as London has no free clusters. Pick another with `atlas_region`, from the regions that offer free clusters in [Atlas's list](https://www.mongodb.com/docs/atlas/reference/amazon-aws/).

3. **GitHub**: make environments `dev` and `prod`. Set:

   | Where | Name | Value |
   | --- | --- | --- |
   | repository variable | `TF_STATE_BUCKET` | bootstrap's `state_bucket` |
   | repository variable | `DEPLOY_ENABLED` | `true` |
   | environment variable | `AWS_ROLE_ARN` | bootstrap's role for that environment |
   | environment variable | `ATLAS_ORG_ID` | your Atlas organisation ID |
   | environment variable | `OPERATORS` | your `sub`, once you've signed in (comma-separated) |
   | environment variable (optional) | `AWS_REGION`, `DOMAIN_NAME`, `API_DOMAIN_NAME`, `CLOUDFLARE_ZONE_ID`, `SIGN_UP` | |
   | environment secret | `MONGODB_ATLAS_CLIENT_ID`, `MONGODB_ATLAS_CLIENT_SECRET` | the Atlas service account |
   | environment secret (with a domain) | `CLOUDFLARE_API_TOKEN` | DNS edit on the zone |
   | environment secret (`dev` only) | `SITE_PASSWORD` | at least 12 characters: dev's pages ask for it, with the username `togglenest` (ADR 0019) |

   The hosted service sets `DOMAIN_NAME` to `app.togglenest.com` and `API_DOMAIN_NAME` to `api.togglenest.com` (ADR 0015). Without `API_DOMAIN_NAME`, apps use `/api/flags` on the web app's address. Both must be in the same Cloudflare zone.

4. **Deploy**: merging to main deploys dev; publishing an app release (a `v*` tag) deploys prod. The public site has its own releases (below). The workflow's summary links the site.

5. **Become an operator**: sign up on the site, find your `sub` (it's in the ID token, or the API's access logs), set `OPERATORS`, and deploy again.

## The public site

`togglenest.com` is separate (`deploy/terraform/site`, ADR 0017). You don't need it to run your own Togglenest. To set it up:

1. Make sure bootstrap ran with `-var 'environments=["dev","prod","site"]'`, so there's a deploy role for it. If it didn't, run it again with that.
2. Make a GitHub environment called `site`, with the variables `AWS_ROLE_ARN`, `DOMAIN_NAME` (`togglenest.com`) and `CLOUDFLARE_ZONE_ID`, and the secret `CLOUDFLARE_API_TOKEN`.
3. In Cloudflare, turn on Email Routing for the domain and forward `hello@` to an inbox someone reads. Remove any existing A, AAAA or CNAME records for the domain and its `www`.
4. The privacy and terms pages say they aren't ready yet. Drafts of the real ones are in `apps/site/drafts`; publish them before people outside the beta can sign up. The deploy refuses any page that still has `draft: true`.
5. Set the repository variable `SITE_DEPLOY_ENABLED` to `true`, and run the **Deploy site** workflow. After that, it deploys when you publish a site release, apart from the app (ADR 0021):

   ```sh
   gh release create site-$(date +%F) --target main --latest=false --title "Site $(date +%F)" --generate-notes
   ```

## Without AWS

The services are plain Docker images configured by environment variables (each service's `.env.example`). Run them with MongoDB (a replica set), any OpenID Connect provider, and a gateway that checks tokens and sets `X-User-Id` (the one in `gateway/` works).
