# The flags service for Docker Compose's `all` profile (ADR 0004).
# Build from the repo root. On AWS it runs on Lambda instead (ADR 0009).
FROM mirror.gcr.io/library/golang:1.27 AS build
WORKDIR /src
COPY libs/go libs/go
COPY services/flags services/flags
WORKDIR /src/services/flags
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOWORK=off go build -trimpath -o /out/flags ./cmd/flags

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/flags /flags
EXPOSE 8182
# The image's own unprivileged user, said explicitly.
USER nonroot:nonroot
ENTRYPOINT ["/flags"]
