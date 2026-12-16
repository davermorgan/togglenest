# Local setup

## You need

- Docker (Docker Desktop on Windows and macOS)
- Go (the version in `go.work`)
- Node (the version in `.node-version`) with pnpm
- [Task](https://taskfile.dev)

Images that come from Docker Hub (MongoDB, the Go build image, oasdiff) are pulled through `mirror.gcr.io`, Google's mirror of Docker Hub, which doesn't rate-limit anonymous pulls the way Docker Hub does on CI's shared runners. In CI, testcontainers pulls through it too (`TESTCONTAINERS_HUB_IMAGE_NAME_PREFIX`). Write new Docker Hub images as `mirror.gcr.io/library/<name>` (official images) or `mirror.gcr.io/<owner>/<name>`.

## Start

```sh
pnpm install
task dev
```

`task dev` starts MongoDB, mock-oidc, the gateway and both services in Docker, then the web app on http://localhost:5180.

To work on a service, start the rest with `task up` and run it from source: `task identity` or `task flags` (they read `.env`, or `.env.example`).

| What | Where |
| --- | --- |
| Web app | http://localhost:5180 |
| Public site (`task site`) | http://localhost:5190 |
| API (gateway) | http://localhost:8180/api |
| Sign-in (mock-oidc) | http://localhost:8190/default |
| identity | http://localhost:8181 |
| flags | http://localhost:8182 |
| MongoDB | mongodb://localhost:27018/?directConnection=true |
| Grafana (`task up:observability`) | http://localhost:3010 |

## Signing in

mock-oidc's page offers test users. **Ops** is the local operator: join without a code, then make invite codes under *Invite codes*. Sign in as **Sam** in another browser profile and join with one. *Someone else* lets you type any `sub`.

## Trying OFREP

Make a project, a flag and an SDK key in the web app, then:

```sh
curl -s -X POST http://localhost:8180/api/flags/ofrep/v1/evaluate/flags/new-checkout \
  -H "X-API-Key: tn_..." -H "Content-Type: application/json" \
  -d '{"context":{"targetingKey":"user-1"}}'
```

## Tests

`task test` runs everything; Go integration tests start MongoDB with testcontainers, so Docker must be running. End to end: `task up:all`, then `task e2e`.

## Resetting

`task down` stops everything and keeps data; `task reset` wipes it.
