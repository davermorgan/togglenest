# Security policy

## Reporting a vulnerability

Please don't open a public issue for a security problem.

Report it privately through GitHub: on the repository's **Security** tab, choose **Report a vulnerability**. If you can't use GitHub, email hello@togglenest.com with "Security" in the subject.

Include what you found, how to reproduce it, and what someone could do with it. You'll get a reply within a few days. Once it's fixed we'll publish an advisory and credit you, unless you'd rather not be named.

## What's covered

- The code in this repository: the services, the gateway, the web app, the public site and the Terraform.
- The hosted service at togglenest.com and its API.

Please don't test against other people's data on the hosted service, run denial-of-service tests, or use social engineering. Run your own copy (see the README) to try things out.

## Supported versions

Fixes go into `main` and the next release. Older releases don't get backported fixes.
