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
   terraform -chdir=deploy/terraform/bootstrap apply -var 'github_repository=<owner>/<repo>'
   ```

   It makes the state bucket and a deploy role per GitHub environment.

2. **Atlas**: make an organisation and a service account with Organization Owner, and note its ID.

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
   | repository variable | `DOCKERHUB_USERNAME` | a Docker Hub account, for CI's image pulls |
   | repository secret | `DOCKERHUB_TOKEN` | a read-only Docker Hub access token for that account; also as a Dependabot secret |

   The hosted service sets `DOMAIN_NAME` to `app.togglenest.com` and `API_DOMAIN_NAME` to `api.togglenest.com` (ADR 0015). Without `API_DOMAIN_NAME`, apps use `/api/flags` on the web app's address. Both must be in the same Cloudflare zone.

   CI pulls its images (MongoDB, oasdiff, and the Go tests' testcontainers) from Docker Hub, which rate-limits anonymous pulls from GitHub's runners. Without the Docker Hub account CI still runs, pulling anonymously, but fails when the limit is hit.

4. **Deploy**: push to main for dev; publish a release for prod. The workflow's summary links the site.

5. **Become an operator**: sign up on the site, find your `sub` (it's in the ID token, or the API's access logs), set `OPERATORS`, and deploy again.

## Without AWS

The services are plain Docker images configured by environment variables (each service's `.env.example`). Run them with MongoDB (a replica set), any OpenID Connect provider, and a gateway that checks tokens and sets `X-User-Id` (the one in `gateway/` works).
