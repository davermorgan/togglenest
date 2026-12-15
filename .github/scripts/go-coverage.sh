#!/bin/sh
# Runs a Go module's tests and fails if coverage is below the minimum (ADR 0011).
# Not counted: generated code (internal/api and the clients under it), main
# packages (cmd/), and test helpers (servicetest, telemetrytest).
# Go measures statements, not branches, so this checks statement coverage.
#
# Usage: go-coverage.sh <module dir> [minimum percent, default 80]
set -eu

dir=$1
min=${2:-80}
cd "$dir"

pkgs=$(go list ./... | grep -v -e '/cmd/' -e '/internal/api$' -e '/internal/api/' -e 'test$' | paste -sd, -)
go test -coverpkg="$pkgs" -coverprofile=cover.out ./...

total=$(go tool cover -func=cover.out | awk '/^total:/ { sub("%", "", $3); print $3 }')
echo "$dir: $total% of statements covered (minimum $min%)"
if ! awk -v t="$total" -v m="$min" 'BEGIN { exit !(t >= m) }'; then
  echo "::error::$dir coverage is $total%, below $min%"
  exit 1
fi
