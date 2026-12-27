# Architecture decision records

Short records of significant decisions: the context, what we chose, and what follows from it. Records aren't edited after they're accepted. To change a decision, write a new record that supersedes the old one.

Copy [0000-template.md](0000-template.md) and use the next number.

| # | Decision | Status |
| --- | --- | --- |
| [0001](0001-openfeature-over-ofrep.md) | OpenFeature, evaluated over OFREP | Accepted |
| [0002](0002-go-rest-spec-first.md) | Go services with RESTful APIs, spec first | Accepted |
| [0003](0003-monorepo-macro-services-mongodb.md) | One monorepo, macro services, a MongoDB database each | Accepted |
| [0004](0004-gateway-and-local-development.md) | A gateway at the edge, and local development with Docker Compose | Accepted |
| [0005](0005-how-go-services-are-built.md) | How Go services are built, and how they call each other | Accepted |
| [0006](0006-sign-in-accounts-and-invites.md) | Sign-in with any OpenID Connect provider; accounts, organisations and invite codes | Accepted |
| [0007](0007-evaluation-with-sdk-keys.md) | Evaluation is authenticated with SDK keys, and open to browsers | Accepted |
| [0008](0008-web-admin-stack.md) | The web admin app's stack | Accepted |
| [0009](0009-aws-serverless-terraform.md) | The hosted service runs serverless on AWS, built with Terraform | Accepted |
| [0010](0010-telemetry-opentelemetry.md) | Telemetry through OpenTelemetry | Accepted |
| [0011](0011-testing-and-ci.md) | Testing and CI | Accepted |
| [0012](0012-releases-and-commits.md) | Conventional Commits, and releases deploy prod | Accepted |
| [0013](0013-apache-2-licence.md) | Apache License 2.0 | Accepted |
| [0014](0014-what-stays-open-and-what-is-paid.md) | What stays open source, and what may be paid for | Accepted |
| [0015](0015-addresses-of-the-hosted-service.md) | Separate addresses for the public site, the web app and the API | Accepted |
| [0016](0016-public-site-in-astro.md) | The public site is static pages built with Astro | Moved to togglenest-site (0022) |
| [0017](0017-hosting-the-public-site.md) | The public site is on S3 and CloudFront, deployed on its own | Moved to togglenest-site (0022) |
| [0018](0018-the-brand.md) | The brand: off is an egg, on is a chick | Accepted |
| [0019](0019-dev-is-behind-a-password.md) | Dev's web pages are behind a password | Accepted |
| [0020](0020-the-voice.md) | The voice: keep it in the nest until it's ready to hatch | Accepted |
| [0021](0021-releases-deploy-the-public-site.md) | The public site has its own releases | Moved to togglenest-site (0022) |
| [0022](0022-the-public-site-has-its-own-repository.md) | The public site has its own private repository | Accepted |
| [0023](0023-alerts-by-email.md) | A budget and alarms that send email | Accepted |
| [0024](0024-backups.md) | Prod's database is backed up daily; dev's isn't | Accepted |
| [0025](0025-security-scanning.md) | Security scanning: static analysis in CI, ZAP against the hosted service, and Aikido to try | Proposed |
| [0026](0026-sign-in-email-through-ses.md) | Sign-in emails go through SES, from the environment's domain | Accepted |
| [0027](0027-targeting-rules-and-rollouts.md) | Targeting rules and percentage rollouts | Accepted |
| [0028](0028-inviting-teammates.md) | Inviting teammates to an organisation | Accepted |
| [0029](0029-the-admin-console.md) | The admin console | Accepted |
| [0030](0030-suspending-and-removing.md) | Suspending and removing accounts and organisations | Accepted |
| [0031](0031-counting-evaluations.md) | Counting evaluations | Accepted |
| [0032](0032-limits.md) | Limits on what an organisation can have | Accepted |
| [0033](0033-notices.md) | Notices in the web app | Accepted |
| [0034](0034-deployment-health-and-links.md) | What's running, and links to the tools that watch it | Accepted |
