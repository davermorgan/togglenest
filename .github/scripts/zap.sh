#!/usr/bin/env bash
# Dynamic scans of a deployed environment with OWASP ZAP (ADR 0025).
#
#   zap.sh baseline <name> <url>   Passive: spiders the site for two minutes
#                                  and looks only at what comes back. Safe
#                                  against any environment.
#   zap.sh api <name> <spec>       Active: attacks every operation in an
#                                  OpenAPI spec, whose servers must be the
#                                  full address. Never against prod.
#
# ZAP_AUTH_HEADER_VALUE, if set, is sent as the Authorization header on every
# request to ZAP_AUTH_HEADER_SITE (a host): dev's password, or a token.
# ZAP_OPTIONS adds ZAP settings (-config key=value ...).
#
# Rules are in .zap/<mode>.tsv: FAIL fails the scan, WARN is reported, IGNORE
# is hidden. Any alert of high risk fails it too. Reports (HTML, JSON and
# Markdown) are written to zap/, and the Markdown to the job summary.
set -euo pipefail

mode=$1 name=$2 target=$3
image=ghcr.io/zaproxy/zaproxy:2.16.1

out="$PWD/zap"
mkdir -p "$out"
# ZAP runs as its own user in the container, and writes its reports here.
chmod a+w "$out"
cp ".zap/$mode.tsv" "$out/$mode.tsv"

case $mode in
  baseline) scan=(zap-baseline.py -t "$target" -m 2) ;;
  api)
    cp "$target" "$out/$name-openapi.yaml"
    scan=(zap-api-scan.py -t "/zap/wrk/$name-openapi.yaml" -f openapi)
    ;;
  *) echo "Unknown mode: $mode" >&2; exit 2 ;;
esac

status=0
docker run --rm -v "$out:/zap/wrk:rw" \
  -e ZAP_AUTH_HEADER_VALUE -e ZAP_AUTH_HEADER_SITE \
  "$image" "${scan[@]}" \
  -c "$mode.tsv" -I \
  -r "$name.html" -J "$name.json" -w "$name.md" \
  ${ZAP_OPTIONS:+-z "$ZAP_OPTIONS"} || status=$?

if [ -f "$out/$name.md" ] && [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  { echo "## ZAP $mode: $name"; cat "$out/$name.md"; } >> "$GITHUB_STEP_SUMMARY"
fi

# 0: passed; 1: a FAIL rule; 2: warnings only (ignored by -I); 3: ZAP failed.
if [ "$status" -ne 0 ]; then
  echo "::error::ZAP $mode scan of $name: exit $status (1 is a FAIL rule, 3 is ZAP itself failing). Report in the zap artifact."
  exit "$status"
fi

high=$(jq '[.site[]?.alerts[]? | select(.riskcode == "3")] | length' "$out/$name.json")
if [ "$high" -gt 0 ]; then
  echo "::error::ZAP $mode scan of $name: $high high-risk alerts. Report in the zap artifact."
  exit 1
fi
