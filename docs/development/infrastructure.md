# Infrastructure

The hosted service runs on AWS (ADR 0009). The same Terraform works in your own account.

## What's made

For each environment (`deploy/terraform/envs/dev`, `envs/prod`, both using `modules/environment`):

- a Cognito user pool and the web app's client, with the managed sign-in pages in the brand (`modules/user-pool`, `branding.tf`)
- a Lambda per service (`modules/service-lambda`), each signing in to Atlas with its IAM role
- an API Gateway HTTP API with a JWT authorizer, and open routes for OFREP (`modules/http-api`)
- an S3 bucket and CloudFront distribution for the web app, with `/api/*` going to the API (`modules/static-site`), served with security headers: a content security policy that allows only the app's own files and the sign-in provider, HSTS, and no framing. A self-hosted deployment with another OpenID Connect provider adds its origins to `connect_origins`, or sign-in is blocked.
- an Atlas project with a free M0 cluster (`modules/mongodb-atlas`)
- with a domain: an ACM certificate and DNS records in Cloudflare (`modules/certificate`), and optionally the API's own address for apps (`modules/api-domain`)

## Setting up

1. **Bootstrap**, once per AWS account, with your own credentials:

   ```sh
   terraform -chdir=deploy/terraform/bootstrap init
   terraform -chdir=deploy/terraform/bootstrap apply -var 'github_repository=<repository>'
   ```

   It makes the state bucket and a deploy role per GitHub environment.

   `<repository>` must match the start of the `sub` in GitHub's tokens. Repositories made since July 2026 use owner and repository IDs, such as `octo-org@123456/octo-repo@456789`; older ones use `owner/repo`. `gh api repos/<owner>/<repo>/actions/oidc/customization/sub` shows yours as `sub_claim_prefix`, after `repo:`. With the wrong one, deploys fail when they try to take the role.

   To have AWS email you when spending runs high, add `-var 'budget_email=you@example.com'`, and `-var 'monthly_budget_usd=20'` to change the budget from its $10 (ADR 0023).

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
   | environment variable (optional) | `MAX_MEMBERS` | how many people an organisation can have, counting invites waiting: 1 to 100. 6 if you leave it out, for a beta (ADR 0028) |
   | environment variable (optional) | `OPERATOR_ACR` | the `acr` values a sign-in needs for the admin console, comma-separated (ADR 0029). Leave it out until your sign-in provider puts `acr` in its tokens, or operators can't get in |
   | environment variable (optional, with a domain) | `SES_EMAIL` | `true` to send sign-in emails through SES, once the account has production access (below, ADR 0026) |
   | environment secret | `MONGODB_ATLAS_CLIENT_ID`, `MONGODB_ATLAS_CLIENT_SECRET` | the Atlas service account |
   | environment secret (with a domain) | `CLOUDFLARE_API_TOKEN` | DNS edit on the zone |
   | environment variable (optional) | `CONSOLE_LINKS` | more links for the admin console, such as Grafana's: one a line, a name and then a URL, without a password. The AWS, Atlas and GitHub ones are made for you (ADR 0034) |
   | environment secret (optional) | `ALERT_EMAIL` | where the environment's alarms send email (ADR 0023). A secret, so it stays out of the public logs. Follow the link in the email AWS sends to confirm it |
   | environment secret (`dev` only) | `SITE_PASSWORD` | at least 12 characters: dev's pages ask for it, with the username `togglenest` (ADR 0019) |

   The hosted service sets `DOMAIN_NAME` to `app.togglenest.com` and `API_DOMAIN_NAME` to `api.togglenest.com` (ADR 0015). Without `API_DOMAIN_NAME`, apps use `/api/flags` on the web app's address. Both must be in the same Cloudflare zone.

4. **Deploy**: merging to main deploys dev; publishing an app release (a `v*` tag) deploys prod. The workflow's summary links the site.

5. **Become an operator**: sign up on the site, find your `sub` (it's in the ID token, or the API's access logs), set `OPERATORS`, and deploy again.

6. **Back up prod** (ADR 0024): after prod's first deploy, in Atlas, open the prod project's **Backups** section and choose **Add daily backups** ($0.10 a day, at most $3 a month; it needs a payment method). Terraform can't turn this on. If Atlas doesn't offer it yet, check again later. Prod's cluster has termination protection: to delete it on purpose, turn that off first.

7. **Sign-in emails** (ADR 0026): with a domain, each deploy sets up SES to send from it, but Cognito keeps its own sender (at most 50 emails a day) until you switch. New AWS accounts can only send to addresses they've verified, so first ask for production access: in the SES console, **Get set up** → **Request production access**, saying the mail is sign-up codes and password resets for people who signed up, that SES's suppression list handles bounces and complaints, and roughly how many a day. Once AWS agrees (usually within a day), set `SES_EMAIL` to `true` in each environment and deploy.

## Security scans

ADR 0025. On every change, CI's Security job looks for secrets (gitleaks) and code problems (Semgrep) in what the change adds; the Go job runs govulncheck and the Terraform job Checkov; CodeQL runs in GitHub's default setup. After each deploy of dev, ZAP scans the web app passively. Weekly (Sundays, early) and on demand, **Security** (`security.yml`) runs every static scan in full, an active ZAP scan of dev's API, and a passive ZAP scan of prod. A failed run is the alert. ZAP's reports are the run's artifacts. The ZAP scans are of our hosted service, so they run only in this repository, not in forks.

- **Never run an active scan against prod.** It creates, changes and deletes data.
- **A Checkov finding to accept**: skip it in `.checkov.yaml` with why, or on the resource with a `#checkov:skip=CKV_...:why` comment. Fixing one in `deploy/terraform/.checkov.baseline`: take it out of the baseline too, or regenerate it (`checkov -d deploy/terraform --config-file .checkov.yaml --create-baseline`).
- **A gitleaks false positive**: allow it in `.gitleaks.toml`. A real secret: revoke it first; deleting the commit doesn't make it secret again.
- **A ZAP alert**: change its level in `.zap/baseline.tsv` or `.zap/api.tsv`, with why.

One-off setup:

1. **CodeQL**: Settings → Advanced Security → Code scanning → CodeQL analysis → **Set up** → **Default**.
2. **Semgrep** (optional): sign up at semgrep.dev with GitHub, add the repository, create a CI token, and `gh secret set SEMGREP_APP_TOKEN`. Without it, Semgrep's community rules run.
3. **Aikido** (a trial): sign up at aikido.dev with GitHub, install its GitHub app on the repository, and add `app.togglenest.com` and `api.togglenest.com` as domains.

## The public site

`togglenest.com` has its own private repository, `togglenest-site`, with its own deploys (ADR 0022). You don't need it to run your own Togglenest.

## Without AWS

The services are plain Docker images configured by environment variables (each service's `.env.example`). Run them with MongoDB (a replica set), any OpenID Connect provider, and a gateway that checks tokens and sets `X-User-Id` from `sub` and `X-Auth-Acr` from `acr`, removing any the client sent (the one in `gateway/` works).
