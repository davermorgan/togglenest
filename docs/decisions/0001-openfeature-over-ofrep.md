# 0001. OpenFeature, evaluated over OFREP

- Status: Accepted
- Date: 2026-12-14

## Context

Togglenest is a feature-flag service for apps that use [OpenFeature](https://openfeature.dev), the vendor-neutral flag API. An app talks to a flag service through an OpenFeature *provider*. Most services ship their own provider for every language, which is a lot to build and keep up to date.

The OpenFeature Remote Evaluation Protocol (OFREP) is a standard HTTP API for evaluating flags. OpenFeature publishes OFREP providers for many languages, including JavaScript in the browser and on servers, Go, Java, .NET and Python. Any service that speaks OFREP works with all of them.

## Decision

- Apps evaluate flags over **OFREP** (spec v0.4.0): `POST /ofrep/v1/evaluate/flags/{key}` for one flag, and `POST /ofrep/v1/evaluate/flags` for all of them, with `ETag`/`If-None-Match` so clients poll cheaply. Togglenest ships **no providers of its own**: apps use OpenFeature's OFREP providers.
- The OFREP operations are in the flags API's spec (`api/flags/openapi.yaml`) like any other, under `/flags/ofrep/`, and answer in OFREP's own shapes, not Problem Details: `{key, reason, variant, value}` on success, `{key, errorCode, errorDetails}` on failure, and 401 with no body without a valid key.
- A flag that's off in an environment answers `reason: DISABLED` with **no value**, so the SDK uses the default in the app's code. A flag that's on serves its chosen variant with `reason: STATIC`.
- The first cut has no targeting: the evaluation context is accepted and checked, but not used. Rules (`TARGETING_MATCH`) and percentage rollouts (`SPLIT`) come later, in the same protocol.

## Consequences

- Every OpenFeature language with an OFREP provider works on day one, and moving to or from another OFREP service needs no code change.
- OFREP's error shapes differ from the rest of the API's, so the flags service has a second error path (`internal/httpapi/ofrep.go`), including for requests the spec validator rejects.
- Evaluation is remote: an app asks Togglenest over the network, and browsers poll the bulk endpoint. Local evaluation in the SDK would need a provider of our own.
