# The local gateway, for Docker Compose only (ADR 0004). Build from the repo root.
FROM mirror.gcr.io/library/golang:1.27 AS build
WORKDIR /src
COPY libs/go libs/go
COPY gateway gateway
WORKDIR /src/gateway
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOWORK=off go build -trimpath -o /out/gateway ./cmd/gateway

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/gateway /gateway
EXPOSE 8080
# The image's own unprivileged user, said explicitly.
USER nonroot:nonroot
ENTRYPOINT ["/gateway"]
