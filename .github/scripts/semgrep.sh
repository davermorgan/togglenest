#!/usr/bin/env bash
# Static analysis of the code with Semgrep (ADR 0025).
#
# With SEMGREP_APP_TOKEN set, `semgrep ci` runs against Semgrep's platform:
# its rules and policies, findings in its dashboard, and on a pull request
# only what the change adds. Without it (e.g. Dependabot's pull requests,
# which get no secrets), the community rules from Semgrep's registry, and
# only findings that are new since <base>, if given.
#
# Usage: semgrep.sh [<base commit>]
set -euo pipefail

version=1.190.0
pipx install --quiet "semgrep==$version" > /dev/null

if [ -n "${SEMGREP_APP_TOKEN:-}" ]; then
  exec semgrep ci
fi

args=(scan --metrics off --error
  --config p/default --config p/golang --config p/typescript --config p/react
  --config p/github-actions)
if [ -n "${1:-}" ]; then
  args+=(--baseline-commit "$1")
fi
exec semgrep "${args[@]}"
