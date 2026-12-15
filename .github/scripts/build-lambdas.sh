#!/usr/bin/env bash
# Builds every Lambda (ARM, provided.al2023): each command in
# services/<service>/cmd/<command> goes to build/lambda/<command>/bootstrap,
# where Terraform zips and deploys it (deploy/terraform/modules/service-lambda).
#
# The build is reproducible (-trimpath, no VCS stamp), so Terraform only
# updates a function when its code really changed.
set -euo pipefail

for cmd in services/*/cmd/*/; do
  cmd="${cmd%/}"
  service_dir="${cmd%/cmd/*}"
  name="${cmd##*/}"
  out="build/lambda/$name"
  mkdir -p "$out"
  (
    cd "$service_dir"
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build \
      -tags lambda.norpc -trimpath -buildvcs=false -ldflags="-s -w" \
      -o "../../$out/bootstrap" "./cmd/$name"
  )
  echo "built $out/bootstrap"
done
