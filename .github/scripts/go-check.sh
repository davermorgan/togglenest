#!/usr/bin/env bash
# CI's checks for one Go module: generated code matches the spec, gofmt, go
# vet, govulncheck, then the tests with coverage (go-coverage.sh). CI runs it for each
# module ci-changes.sh lists, in one job (ADR 0011).
#
# Usage: go-check.sh <module dir>
set -euo pipefail

m=$1

go -C "$m" generate ./...
git diff --exit-code -- "$m" || {
  echo "::error::$m: generated code is out of date with its spec. Run task generate and commit the result."
  exit 1
}

unformatted=$(gofmt -l "$m")
if [ -n "$unformatted" ]; then
  echo "::error::$m: not gofmt'ed: $unformatted"
  exit 1
fi

go -C "$m" vet ./...

# Only vulnerabilities in code the module calls, in its dependencies or the
# standard library: a fix is usually a dependency or Go update (ADR 0025).
go -C "$m" run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./... || {
  echo "::error::$m: govulncheck found vulnerabilities the code reaches (above)."
  exit 1
}

# Unit and integration tests; integration tests start MongoDB with
# testcontainers, using the runner's Docker (ADR 0011).
sh .github/scripts/go-coverage.sh "$m"
