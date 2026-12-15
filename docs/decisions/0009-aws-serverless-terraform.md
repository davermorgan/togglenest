# 0009. The hosted service runs serverless on AWS, built with Terraform

- Status: Accepted
- Date: 2026-12-14

## Context

The hosted service should cost almost nothing while it's small, and self-hosters should be able to reproduce it.

## Decision

- **AWS, serverless**: each service is a **Lambda** (ARM, `provided.al2023`, adapted by `libs/go/lambdahttp`), behind **API Gateway** (HTTP API) with a JWT authorizer, and open routes for OFREP (ADR 0007).
- The web app is static files in **S3**, served by **CloudFront**, which also sends `/api/*` to API Gateway.
- **MongoDB Atlas** (a free M0 cluster per environment to start), which services sign in to with their Lambda's IAM role: no database passwords.
- **Terraform** in `deploy/terraform`: `bootstrap` (state bucket, deploy roles for GitHub's OIDC), reusable `modules`, and `envs/dev` and `envs/prod`. Togglenest has its own environments.
- A domain is **optional**: with one, an ACM certificate validated through **Cloudflare** DNS; without, CloudFront's own address.
- API Gateway throttles requests, which caps cost and connections to the database.

## Consequences

- Near-zero cost at rest; cold starts add latency to the first request.
- Lambda has no fixed outbound address, so Atlas's access list is open and IAM is the gate.
- A self-hoster can apply the same Terraform in their own account, or run the Docker images anywhere else.
