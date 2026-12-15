# 0010. Telemetry through OpenTelemetry

- Status: Accepted
- Date: 2026-12-14

## Context

We need logs, traces and metrics locally and in the hosted service, without tying self-hosters to a vendor.

## Decision

- Services use **OpenTelemetry** through `libs/go/telemetry`: structured JSON logs (with trace IDs), a span per request named after its operation in the spec, and metrics, exported over **OTLP** when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- Attributes are prefixed `togglenest.` (e.g. `togglenest.project.id`, `togglenest.flag.key`). Never the evaluation context, SDK secrets, or query strings.
- Locally, `task up:observability` runs Grafana's all-in-one `otel-lgtm` container on http://localhost:3010.
- On Lambda, the OpenTelemetry collector layer can run beside each function and export wherever its config says.

## Consequences

- Any OTLP backend works; nothing is sent if the endpoint is empty.
- The web app doesn't send telemetry yet.
