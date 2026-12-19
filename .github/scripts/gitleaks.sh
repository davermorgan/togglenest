#!/usr/bin/env bash
# Looks for secrets with gitleaks (ADR 0025), in the commits of a range, or
# in the whole history with none. Known false positives are allowed in
# .gitleaks.toml. Findings are redacted in the output.
#
# Usage: gitleaks.sh [<git log range>, e.g. BASE..HEAD]
set -euo pipefail

version=8.30.1
sha256=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb
dir="${RUNNER_TEMP:-/tmp}/gitleaks-$version"

if [ ! -x "$dir/gitleaks" ]; then
  mkdir -p "$dir"
  curl -sSfL -o "$dir/gitleaks.tar.gz" \
    "https://github.com/gitleaks/gitleaks/releases/download/v$version/gitleaks_${version}_linux_x64.tar.gz"
  echo "$sha256  $dir/gitleaks.tar.gz" | sha256sum -c --quiet
  tar -xzf "$dir/gitleaks.tar.gz" -C "$dir" gitleaks
fi

args=(git . --config .gitleaks.toml --redact --no-banner --verbose --exit-code 1)
if [ -n "${1:-}" ]; then
  args+=(--log-opts "$1")
fi

"$dir/gitleaks" "${args[@]}" || {
  echo "::error::gitleaks found what looks like a secret (above, redacted). If it's real, revoke it: removing the commit doesn't make it secret again. If it isn't, allow it in .gitleaks.toml."
  exit 1
}
