# Development workflow

1. **Agree what's changing** in an issue, if it's more than a small fix.
2. **Change the spec first** if the API changes (`api/<service>/openapi.yaml`), then `task generate`. Run `pnpm lint:api`.
3. **Write a decision record** for anything significant (docs/decisions).
4. **Build it with tests**: domain tests with fakes, integration tests through the HTTP handler against MongoDB, web tests with MSW, and an end-to-end test for new journeys.
5. **Check**: `task lint` and `task test`.
6. **Commit** with Conventional Commits (`feat(flags): add percentage rollouts`). Enable the hooks once: `git config core.hooksPath .githooks`. The pre-commit hook also looks for secrets if [gitleaks](https://github.com/gitleaks/gitleaks) is installed (`brew install gitleaks`, ADR 0025).
7. **Open a pull request.** CI runs what the change needs. Merging to main deploys dev; a release deploys prod (ADR 0012).
