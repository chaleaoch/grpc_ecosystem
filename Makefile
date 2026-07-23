# gRPC Ecosystem Demo — 用代码把周边生态尽量接上，而不是堆文档链接。
#
# 本仓库能本地跑的：
#   A 核心 gRPC / Protobuf / Status
#   B Buf lint + generate + Protovalidate
#   C Health / Reflection / Channelz + ghz 脚本
#   D grpc-gateway + OpenAPI + Connect + Envoy(gRPC-Web)
#   E 自定义 Resolver + round_robin；Envoy / Nginx 反代配置
#   F 拦截器（鉴权 / 限流 / recovery）+ TLS 可选
#   G OpenTelemetry(trace stdout) + Prometheus /metrics
#   H bufconn 测试
#   I gzip + 自定义 compressor
#
# 刻意不做（需要整套基础设施，不是一个 demo 能诚实覆盖的）：
#   Istio/Linkerd/xDS 控制面、ALTS/SPIFFE、云厂商托管、go-zero/Kratos 整框架替换

.PHONY: deps buf-deps generate lint build test run-server run-gateway run-client demo envoy-up envoy-down ghz

deps:
	go mod tidy

buf-deps:
	buf dep update

generate:
	buf generate

lint:
	buf lint

build: generate
	go build -o bin/server ./cmd/server
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/connect ./cmd/connect
	go build -o bin/client ./cmd/client

test:
	go test ./...

run-server:
	./bin/server -grpc-addr :50051 -metrics-addr :9090

run-gateway:
	./bin/gateway -grpc-addr 127.0.0.1:50051 -http-addr :8080

run-connect:
	./bin/connect -addr :8082

run-client:
	./bin/client -addr 127.0.0.1:50051

demo: build
	@bash scripts/demo.sh

envoy-up:
	docker compose -f deploy/envoy/docker-compose.yml up -d

envoy-down:
	docker compose -f deploy/envoy/docker-compose.yml down

ghz:
	bash scripts/ghz.sh
