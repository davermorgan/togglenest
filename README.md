# Togglenest

Open-source feature flags for [OpenFeature](https://openfeature.dev). Turn features on and off for each environment, and let your apps ask over the **OpenFeature Remote Evaluation Protocol (OFREP)**, with OpenFeature's own providers for JavaScript, Go, Java, .NET, Python and more.

Use the hosted service, or run your own: it's Apache-2.0 licensed.

> Togglenest is early. The first version has boolean, string, number and object flags, per-environment on/off, SDK keys, organisations, and invite codes for a private beta. Targeting rules and percentage rollouts come next.

## Using it from an app

Make a project and an SDK key in the web app, then point an OFREP provider at Togglenest:

```ts
import { OpenFeature } from "@openfeature/web-sdk";
import { OFREPWebProvider } from "@openfeature/ofrep-web-provider";

await OpenFeature.setProviderAndWait(
  new OFREPWebProvider({
    baseUrl: "https://<your Togglenest>/api/flags",
    headers: [["X-API-Key", "tn_..."]],
  }),
);

const client = OpenFeature.getClient();
if (client.getBooleanValue("new-checkout", false)) {
  // ...
}
```

On the hosted service the base URL is `https://api.togglenest.com/flags`.

A flag that's off answers with no value, so your code's default (`false` above) applies.

## How it's built

Two Go services, `identity` and `flags`, each with its own MongoDB database and an OpenAPI spec in [`api/`](api/); a gateway that checks sign-in tokens; and a React admin app in [`apps/web`](apps/web). On AWS it's Lambda, API Gateway, CloudFront and Atlas, built with Terraform. See [the architecture overview](docs/architecture/overview.md) and [the decision records](docs/decisions/README.md).

```
api/              OpenAPI specs: the contracts
apps/web/         the admin web app (React, PrimeReact, TanStack Query)
apps/site/        the public site, togglenest.com (Astro)
gateway/          the local stand-in for API Gateway
libs/go/          shared Go code, no domain logic
services/         identity and flags
deploy/compose/   the local stack
deploy/terraform/ AWS
docs/             architecture, decisions, domain, development
```

## Running it locally

You need Docker, Go, Node with pnpm, and [Task](https://taskfile.dev).

```sh
pnpm install
task dev          # MongoDB, sign-in, gateway and services in Docker, then the web app
```

Open http://localhost:5180 and sign in as **Ops**, the local operator, who can join without an invite code and make codes for others. More in [local setup](docs/development/local-setup.md).

## Running your own

See [infrastructure](docs/development/infrastructure.md) for deploying to your own AWS account, with your own sign-in provider if you like. The Docker images run anywhere with MongoDB and an OpenID Connect provider.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first: specs change before code, commits follow Conventional Commits, and `task test` should pass. Report security problems privately, as [SECURITY.md](SECURITY.md) says.

## Licence

[Apache License 2.0](LICENSE).
