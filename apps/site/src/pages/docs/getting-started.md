---
layout: ../../layouts/Article.astro
title: Getting started
description: Make your first flag in Togglenest and read it from your app with OpenFeature.
---

You'll make a flag, hatch it, and read it from your app. You need an invite code for the hosted service, which you can get by emailing [hello@togglenest.com](mailto:hello@togglenest.com?subject=Togglenest%20invite), or [your own Togglenest](https://github.com/davermorgan/togglenest/blob/main/docs/development/infrastructure.md).

## Make a flag

1. Sign in at [app.togglenest.com](https://app.togglenest.com) and join with your invite code. You get an organisation of your own.
2. Under **New project**, type a name and choose **Create project**. A project holds the flags for one app.
3. Choose **New flag**, give it the key `new-checkout`, and choose **Create flag**. It starts in the nest: switched off everywhere.
4. Switch it on under **Development** to hatch it there.

## Make an SDK key

Your app uses an SDK key to read flags. Each key works for one project in one environment.

1. Open the **SDK keys** tab.
2. Type a name, choose **Development**, and choose **Create key**.
3. Copy the key, which starts with `tn_`. It's only shown once.

## Connect your app

Use OpenFeature's SDK for your language with its OFREP provider. The base URL is `https://api.togglenest.com/flags`, or `https://<your address>/api/flags` if you run your own.

### In the browser

```sh
npm install @openfeature/web-sdk @openfeature/core @openfeature/ofrep-web-provider
```

```ts
import { OpenFeature } from "@openfeature/web-sdk";
import { OFREPWebProvider } from "@openfeature/ofrep-web-provider";

await OpenFeature.setProviderAndWait(
  new OFREPWebProvider({
    baseUrl: "https://api.togglenest.com/flags",
    headers: [["X-API-Key", "tn_..."]],
    pollInterval: 60_000,
  }),
);

const client = OpenFeature.getClient();
const newCheckout = client.getBooleanValue("new-checkout", false);
```

`pollInterval` checks for changes every 60 seconds. Without it, flags refresh when the page loads and when someone comes back to the tab.

Anyone can see a key used in a browser. That's expected: it can only read flags. Don't put secrets in flag values.

### On a Node.js server

```sh
npm install @openfeature/server-sdk @openfeature/core @openfeature/ofrep-provider
```

```ts
import { OpenFeature } from "@openfeature/server-sdk";
import { OFREPProvider } from "@openfeature/ofrep-provider";

await OpenFeature.setProviderAndWait(
  new OFREPProvider({
    baseUrl: "https://api.togglenest.com/flags",
    headers: [["X-API-Key", process.env.TOGGLENEST_KEY ?? ""]],
  }),
);

const client = OpenFeature.getClient();
const newCheckout = await client.getBooleanValue("new-checkout", false);
```

### In Go

```sh
go get github.com/open-feature/go-sdk github.com/open-feature/go-sdk-contrib/providers/ofrep
```

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/open-feature/go-sdk-contrib/providers/ofrep"
	"github.com/open-feature/go-sdk/openfeature"
)

func main() {
	provider := ofrep.NewProvider(
		"https://api.togglenest.com/flags",
		ofrep.WithApiKeyAuth(os.Getenv("TOGGLENEST_KEY")),
	)
	if err := openfeature.SetProviderAndWait(provider); err != nil {
		log.Fatal(err)
	}

	client := openfeature.NewClient("shop")
	newCheckout, _ := client.BooleanValue(context.Background(), "new-checkout", false, openfeature.EvaluationContext{})
	fmt.Println(newCheckout)
}
```

### In other languages

OpenFeature lists its providers in [its ecosystem directory](https://openfeature.dev/ecosystem). Look for OFREP, then give the provider the base URL above and send your key as `X-API-Key` or `Authorization: Bearer`.

## Check it without an SDK

```sh
curl -X POST https://api.togglenest.com/flags/ofrep/v1/evaluate/flags/new-checkout \
  -H "X-API-Key: tn_..." \
  -H "Content-Type: application/json" \
  -d '{"context": {"targetingKey": "user-1"}}'
```

With the flag on, you get its value:

```json
{ "key": "new-checkout", "value": true, "variant": "on", "reason": "STATIC" }
```

While it's off and still in the nest, the reason is `DISABLED` and there's no value, so the SDK returns the default from your code.

If you get a `401`, check the key. If you get a `404`, check the flag's key, and that the SDK key belongs to the same project.

## Hatch it in production

Make a second SDK key for **Production** and use it in your production app. The flag stays in the nest there until you switch it on.
