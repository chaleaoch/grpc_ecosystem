# gRPC Ecosystem Demo

把 `grpc_demo/docs/ECOSYSTEM.md` 里**能本地跑的周边能力**接到可运行代码，而不是文档目录。

路径：`/home/chaleaoch/project/grpc_ecosystem`

## 一键看效果

```bash
cd /home/chaleaoch/project/grpc_ecosystem
make deps && make demo
```

会起 gRPC server + HTTP gateway，跑 client 场景，并 curl gateway / metrics。

## 进程与端口

| 进程 | 端口 | 作用 |
|------|------|------|
| `bin/server` | `:50051` gRPC | 业务 + Health + Reflection + Channelz |
| | `:9090` | Prometheus `/metrics`、`/healthz` |
| `bin/gateway` | `:8080` | grpc-gateway HTTP/JSON + OpenAPI |
| `bin/connect` | `:8082` | Connect（HTTP/JSON 或 proto） |
| Envoy（可选） | `:8081` | gRPC-Web 代理 |

Token：`eco-secret`

## 代码对应生态（对照 ECOSYSTEM）

| 生态项 | 本仓库落点 |
|--------|------------|
| grpc-go / Protobuf / Status | `cmd/server`、`internal/service` |
| Buf lint / generate | `buf.yaml`、`buf.gen.yaml`、`make generate` |
| Protovalidate | proto 里 `buf.validate` + `internal/validate` |
| Health / Reflection / Channelz | `cmd/server/main.go` 注册 |
| grpc-gateway + OpenAPI | `cmd/gateway`、`gen/ecosystem.swagger.json` |
| Connect | `cmd/connect` |
| OpenTelemetry + Prometheus | `internal/otelsetup`、`otelgrpc`、`:9090/metrics` |
| 拦截器 / 鉴权 / 限流 | `internal/interceptors`、`internal/ratelimit` |
| gzip + 自定义 compressor | `internal/codec`（flate）+ client `compress` |
| 自定义 Resolver + RR | `internal/resolver`、`client -scenario lb` |
| Envoy gRPC-Web | `deploy/envoy/`、`make envoy-up` |
| Nginx grpc_pass | `deploy/nginx/grpc_pass.conf` |
| ghz 压测 | `scripts/ghz.sh` |
| bufconn 测试 | `internal/service/eco_test.go` |

## 刻意没做成「假完整」的

这些需要整套基础设施，硬塞进一个 demo 没有意义：

- Istio / Linkerd / 完整 xDS 控制面
- ALTS / SPIFFE
- 云厂商托管（GKE/Cloud Run 文档级）
- go-zero / Kratos / Kitex（那是换框架，不是 gRPC 周边接线）

## 常用命令

```bash
make build
make run-server          # 终端 1
make run-gateway         # 终端 2：HTTP :8080
make run-connect         # 可选：Connect :8082
make run-client

# HTTP
curl -s http://127.0.0.1:8080/v1/echo -H 'content-type: application/json' -d '{"message":"hi"}'
curl -s http://127.0.0.1:8080/openapi.json | head

# Connect
curl -s --http1.1 http://127.0.0.1:8082/ecosystem.v1.EcoService/Echo \
  -H 'content-type: application/json' -H 'authorization: Bearer eco-secret' \
  -d '{"message":"connect"}'

# 多后端 LB
./bin/server -grpc-addr :50051 -id s1 &
./bin/server -grpc-addr :50052 -id s2 &
./bin/server -grpc-addr :50053 -id s3 &
./bin/client -scenario lb -backends 127.0.0.1:50051,127.0.0.1:50052,127.0.0.1:50053

# Envoy gRPC-Web
make envoy-up   # :8081
make envoy-down

# 压测（需安装 ghz）
make ghz
```

## 建议阅读顺序（看代码）

1. `proto/ecosystem/v1/eco.proto` — HTTP 注解 + validate
2. `cmd/server/main.go` — 一条链上挂齐拦截器 / OTel / Channelz
3. `cmd/gateway/main.go` — gRPC → HTTP/JSON
4. `cmd/connect/main.go` — 同业务双协议
5. `deploy/envoy/envoy.yaml` — 浏览器侧 gRPC-Web
6. `cmd/client/main.go` — 各场景怎么打
