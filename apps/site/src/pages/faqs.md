---
layout: ../layouts/Article.astro
title: Frequently asked questions
description: What Togglenest does, how it works with OpenFeature, what it costs, and how to run your own.
---

## The basics

### What's a feature flag?

A named setting your app checks while it's running, such as `new-checkout`. If a feature isn't ready, release the code with its flag switched off: the feature stays in the nest. When it's ready to hatch, switch the flag on, without another deploy. If something goes wrong, switch it off and it's back in the nest.

### What's OpenFeature?

[OpenFeature](https://openfeature.dev) is an open standard for reading feature flags, with SDKs for many languages. Your code talks to OpenFeature, and OpenFeature talks to a flag service such as Togglenest.

### Why isn't there a Togglenest SDK?

You don't need one. Togglenest speaks the OpenFeature Remote Evaluation Protocol (OFREP), and OpenFeature already publishes providers for it. Switching to or from another OFREP service means changing an address and a key, not your code.

### What hasn't hatched yet?

Togglenest is early. You can switch a flag on or off and choose its value in each environment. You can't yet target particular users, roll out to a percentage of them, or invite teammates to your organisation. They're next to hatch.

## Using it

### How quickly does a change reach my app?

- **On a server:** the next time your code reads the flag, because OpenFeature's server providers ask Togglenest each time.
- **In a browser:** when the page loads, or when someone comes back to the tab. Set `pollInterval` to check regularly as well, as in the [getting started guide](/docs/getting-started/#in-the-browser).

### What happens if Togglenest can't be reached?

On a server, OpenFeature returns the default written in your code. In a browser, the provider keeps using the last values it fetched, and uses your defaults if it has none. Choose defaults that are safe to fall back to.

### Is it safe to put an SDK key in browser code?

Yes. A key can only read flags for one project in one environment, and can't change anything. Anyone can read those values though, so don't keep secrets in them. If you need to replace a key, revoke it and make another.

### What do you do with the user details my app sends?

OpenFeature can send details about a user, called the evaluation context, with each request. Togglenest checks that they're valid, then discards them. It doesn't store or log them. You don't need to send any yet, because they don't affect the answer until targeting rules arrive.

## Hosting and cost

### How do I join the hosted service?

It's in private beta, and you need an invite code to join. Email [hello@togglenest.com](mailto:hello@togglenest.com?subject=Togglenest%20invite) and tell us a little about the app you'd use it for.

### What does it cost?

Running your own is free. Prices for the hosted service haven't been set.

### Will features move behind a paywall?

No. Nothing released as open source will move behind payment later. Everything one team needs stays open source, including targeting rules and percentage rollouts when they arrive. We may charge for hosting and support, and for things larger organisations need, such as audit logs, approvals and separate single sign-on for each organisation. The [full decision](https://github.com/davermorgan/togglenest/blob/main/docs/decisions/0014-what-stays-open-and-what-is-paid.md) is public.

### What do I need to run my own?

Docker, MongoDB, and a sign-in provider that supports OpenID Connect. There's also Terraform for AWS. The [hosting guide](https://github.com/davermorgan/togglenest/blob/main/docs/development/infrastructure.md) explains both.

### Can I use it commercially?

Yes. The [Apache License 2.0](https://github.com/davermorgan/togglenest/blob/main/LICENSE) lets you use, change and host it, including commercially, as long as you keep the notices.
