#!/usr/bin/env bash
# 需要本机安装 ghz: https://ghz.sh/
set -euo pipefail
ADDR="${1:-127.0.0.1:50051}"
TOKEN="${TOKEN:-eco-secret}"

if ! command -v ghz >/dev/null 2>&1; then
  echo "ghz not found. Install: go install github.com/bojand/ghz/cmd/ghz@latest"
  exit 1
fi

ghz --insecure \
  --proto proto/ecosystem/v1/eco.proto \
  --import-paths proto:$(pwd) \
  --call ecosystem.v1.EcoService/Echo \
  -d '{"message":"load"}' \
  -m "{\"authorization\":\"Bearer ${TOKEN}\"}" \
  -n 200 -c 10 \
  "${ADDR}"
