#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

pkill -f './bin/server' 2>/dev/null || true
pkill -f './bin/gateway' 2>/dev/null || true
sleep 0.3

./bin/server -grpc-addr :50051 -metrics-addr :9090 -id eco-1 &
SPID=$!
./bin/gateway -grpc-addr 127.0.0.1:50051 -http-addr :8080 &
GPID=$!
cleanup() { kill $SPID $GPID 2>/dev/null || true; }
trap cleanup EXIT
sleep 0.8

echo "=== gRPC client scenarios ==="
./bin/client -scenario all

echo "=== HTTP gateway ==="
curl -sf http://127.0.0.1:8080/v1/echo \
  -H 'content-type: application/json' \
  -d '{"message":"via-gateway"}' | tee /tmp/eco-gateway.json
echo

echo "=== Prometheus metrics (sample) ==="
curl -sf http://127.0.0.1:9090/metrics | head -n 15 || true

echo "=== OpenAPI ==="
curl -sf http://127.0.0.1:8080/openapi.json | head -c 200
echo "..."

echo
echo "DEMO OK"
