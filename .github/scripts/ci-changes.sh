#!/usr/bin/env bash
# Decides which of CI's checks a change needs (ADR 0011), from the list of
# changed files on stdin, one per line. Prints key=value lines for
# $GITHUB_OUTPUT:
#
#   go         the Go modules to check, space-separated (from go.work)
#   node       the web app, public site, tools and their typecheck, tests and build
#   api        the API specs' lint and breaking-change check
#   e2e        the end-to-end tests on the Compose stack
#   terraform  Terraform's format and validate
#
# With --all, or with no files listed (e.g. the first push of a branch, when
# there's nothing to compare with), everything runs. A change to CI itself
# runs everything too.
#
# Usage: git diff --name-only BASE...HEAD | ci-changes.sh [--all]
set -euo pipefail

modules=$(sed -n 's|^[[:space:]]*\./\([^[:space:]]*\).*|\1|p' go.work)

all() {
  echo "go=$(echo $modules)"
  echo "node=true"
  echo "api=true"
  echo "e2e=true"
  echo "terraform=true"
  exit 0
}

[ "${1:-}" = "--all" ] && all

# Nothing reads Markdown but people, except the public site, whose pages are
# Markdown (ADR 0016).
input=$(cat)
[ -z "$input" ] && all
files=$(awk '/^apps\/site\// || !/\.md$/' <<< "$input")
files=$(sed '/^$/d' <<< "$files")

# Only Markdown that nothing reads: nothing to check.
if [ -z "$files" ]; then
  printf 'go=\nnode=false\napi=false\ne2e=false\nterraform=false\n'
  exit 0
fi

changed() { grep -qE "$1" <<< "$files"; }

changed '^\.github/(workflows/ci\.yml|scripts/(ci-changes|go-check|go-coverage)\.sh)$' && all

# Go: a module's own files; anything every module shares; or a spec that one
# of its go:generate lines reads (e.g. services/flags generates its client
# from api/identity).
go=""
shared='^(libs/go/|go\.work|testdata/)'
for m in $modules; do
  if changed "^$m/" || changed "$shared"; then
    go="$go $m"
    continue
  fi
  for spec in $(grep -E '^api/[^/]+/' <<< "$files" | cut -d/ -f2 | sort -u); do
    if grep -rqs --include='*.go' "go:generate.*api/$spec/openapi.yaml" "$m"; then
      go="$go $m"
      break
    fi
  done
done
echo "go=${go# }"

node_files='^(apps/|deploy/terraform/site/|deploy/terraform/modules/static-site/|tools/|packages/|api/|testdata/|package\.json$|pnpm-(lock|workspace)\.yaml$|\.node-version$)'
changed "$node_files" && echo "node=true" || echo "node=false"

changed '^(api/|redocly\.yaml$|package\.json$|pnpm-lock\.yaml$)' && echo "api=true" || echo "api=false"

# Anything that's part of the stack the end-to-end tests run on.
e2e_files='^(apps/web/|api/|gateway/|libs/go/|services/|deploy/compose/|testdata/|go\.work|package\.json$|pnpm-(lock|workspace)\.yaml$|\.node-version$)'
changed "$e2e_files" && echo "e2e=true" || echo "e2e=false"

changed '^deploy/terraform/' && echo "terraform=true" || echo "terraform=false"
