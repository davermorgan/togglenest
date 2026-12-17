# Contributing to Togglenest

Thanks for helping. Issues and pull requests are welcome from anyone.

By taking part you agree to follow the [code of conduct](CODE_OF_CONDUCT.md). To report a security problem, follow the [security policy](SECURITY.md) instead of opening an issue.

## Before you start

- **Bugs**: open an issue with what you did, what you expected and what happened.
- **Small fixes** (typos, docs, an obvious bug): open a pull request straight away.
- **Anything bigger** (a new feature, an API change, a new dependency): open an issue first so we can agree the approach before you spend time on it.

## Setting up

You need Docker, Go (the version in `go.work`), Node (the version in `.node-version`) with pnpm, and [Task](https://taskfile.dev). Then:

```sh
pnpm install
git config core.hooksPath .githooks   # checks commit messages
task dev
```

More in [local setup](docs/development/local-setup.md).

## Making a change

Follow [the development workflow](docs/development/workflow.md). In short:

1. **Fork** the repository and make a branch.
2. **Specs first**: an API change starts in `api/<service>/openapi.yaml`, then `task generate`. Never edit generated code.
3. **Tests with the code**: at least 80% coverage per Go module and for the web app (lines and branches). Integration tests use a real MongoDB through testcontainers, so Docker must be running.
4. **Record decisions**: a significant choice gets a decision record in [docs/decisions](docs/decisions/README.md).
5. **Check**: `task lint` and `task test`.
6. **Commit** with [Conventional Commits](https://www.conventionalcommits.org), scoped by service or app: `feat(flags): add percentage rollouts`, `fix(web): keep the filter after saving`.
7. **Open a pull request** against `main` and fill in the template. Link the issue it closes (`Closes #123`).

Docs and UI text are in British English.

## What happens next

A maintainer approves CI for your first pull request, then reviews it. CI must pass before it can be merged, and we may ask for changes. Merged changes go out in the next release.

## Licence

Togglenest is licensed under the [Apache License 2.0](LICENSE). By contributing, you agree that your contribution is licensed under it too (section 5 of the licence).
