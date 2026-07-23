package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding/gzip"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
	"github.com/chaleaoch/grpc_ecosystem/internal/auth"
	"github.com/chaleaoch/grpc_ecosystem/internal/codec"
	_ "github.com/chaleaoch/grpc_ecosystem/internal/resolver"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:50051", "single backend (ignored if -backends set)")
	backends := flag.String("backends", "", "comma-separated backends for eco:/// LB demo")
	token := flag.String("token", "eco-secret", "bearer token")
	scenario := flag.String("scenario", "all", "all|unary|stream|validate|compress|health|retry|lb|gateway-hint")
	flag.Parse()

	codec.RegisterFlate()

	target := *addr
	serviceConfig := `{
	  "methodConfig": [{
	    "name": [{"service": "ecosystem.v1.EcoService"}],
	    "waitForReady": true,
	    "timeout": "5s",
	    "retryPolicy": {
	      "maxAttempts": 4,
	      "initialBackoff": "0.05s",
	      "maxBackoff": "0.5s",
	      "backoffMultiplier": 2,
	      "retryableStatusCodes": ["UNAVAILABLE"]
	    }
	  }],
	  "loadBalancingConfig": [{"round_robin": {}}]
	}`

	if strings.TrimSpace(*backends) != "" {
		target = "eco:///" + strings.TrimSpace(*backends)
	}

	conn, err := grpc.NewClient(
		target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(auth.Bearer{Token: *token}),
		grpc.WithDefaultServiceConfig(serviceConfig),
	)
	if err != nil {
		log.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	cli := ecosystemv1.NewEcoServiceClient(conn)
	ctx := context.Background()

	switch *scenario {
	case "all":
		runUnary(ctx, cli)
		runValidate(ctx, cli)
		runStream(ctx, cli)
		runCompress(ctx, cli)
		runHealth(ctx, conn)
		runRetry(ctx, cli)
	case "unary":
		runUnary(ctx, cli)
	case "stream":
		runStream(ctx, cli)
	case "validate":
		runValidate(ctx, cli)
	case "compress":
		runCompress(ctx, cli)
	case "health":
		runHealth(ctx, conn)
	case "retry":
		runRetry(ctx, cli)
	case "lb":
		runLB(ctx, cli)
	case "gateway-hint":
		fmt.Println("HTTP gateway: curl -s http://127.0.0.1:8080/v1/echo -H 'content-type: application/json' -d '{\"message\":\"hi\"}'")
		fmt.Println("OpenAPI:      http://127.0.0.1:8080/openapi.json")
		fmt.Println("Metrics:      curl -s http://127.0.0.1:9090/metrics | head")
		fmt.Println("Envoy web:    deploy/envoy + web/index.html")
	default:
		log.Fatalf("unknown scenario %q", *scenario)
	}
}

func runUnary(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	var header metadata.MD
	resp, err := cli.Echo(ctx, &ecosystemv1.EchoRequest{Message: "hello-eco"}, grpc.Header(&header))
	must(err)
	log.Printf("[unary] echo=%q instance=%s header.x-instance-id=%v", resp.Message, resp.InstanceId, header.Get("x-instance-id"))

	item, err := cli.CreateItem(ctx, &ecosystemv1.CreateItemRequest{Name: "widget", Quantity: 3})
	must(err)
	got, err := cli.GetItem(ctx, &ecosystemv1.GetItemRequest{Id: item.Id})
	must(err)
	log.Printf("[unary] item id=%s name=%s qty=%d", got.Id, got.Name, got.Quantity)
}

func runValidate(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	_, err := cli.Echo(ctx, &ecosystemv1.EchoRequest{Message: ""})
	if err == nil {
		log.Fatal("[validate] expected InvalidArgument for empty message")
	}
	log.Printf("[validate] empty message -> %v", err)
}

func runStream(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	ss, err := cli.ServerStream(ctx, &ecosystemv1.StreamRequest{Count: 3})
	must(err)
	for {
		chunk, err := ss.Recv()
		if err == io.EOF {
			break
		}
		must(err)
		log.Printf("[stream] server chunk seq=%d payload=%s", chunk.Seq, chunk.Payload)
	}

	cs, err := cli.ClientStream(ctx)
	must(err)
	for i := 1; i <= 3; i++ {
		must(cs.Send(&ecosystemv1.StreamChunk{Seq: int32(i), Payload: fmt.Sprintf("up-%d", i)}))
	}
	sum, err := cs.CloseAndRecv()
	must(err)
	log.Printf("[stream] client summary received=%d", sum.Received)

	bd, err := cli.BidiChat(ctx)
	must(err)
	must(bd.Send(&ecosystemv1.ChatMessage{From: "client", Text: "ping"}))
	msg, err := bd.Recv()
	must(err)
	log.Printf("[stream] bidi from=%s text=%s", msg.From, msg.Text)
	must(bd.CloseSend())
}

func runCompress(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	resp, err := cli.Echo(ctx, &ecosystemv1.EchoRequest{Message: strings.Repeat("x", 200)}, grpc.UseCompressor(gzip.Name))
	must(err)
	log.Printf("[compress] gzip ok len=%d", len(resp.Message))

	resp2, err := cli.Echo(ctx, &ecosystemv1.EchoRequest{Message: strings.Repeat("y", 200)}, grpc.UseCompressor("flate"))
	must(err)
	log.Printf("[compress] flate ok len=%d", len(resp2.Message))
}

func runHealth(ctx context.Context, conn *grpc.ClientConn) {
	h := healthpb.NewHealthClient(conn)
	resp, err := h.Check(ctx, &healthpb.HealthCheckRequest{Service: "ecosystem.v1.EcoService"})
	must(err)
	log.Printf("[health] status=%s", resp.Status.String())
}

func runRetry(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	// 服务端 fail=true 恒返回 UNAVAILABLE；这里演示客户端会按 service config 重试后仍失败。
	_, err := cli.Echo(ctx, &ecosystemv1.EchoRequest{Message: "retry-me", Fail: true})
	if err == nil {
		log.Fatal("[retry] expected error")
	}
	log.Printf("[retry] after attempts -> %v", err)
}

func runLB(ctx context.Context, cli ecosystemv1.EcoServiceClient) {
	seen := map[string]int{}
	for i := 0; i < 6; i++ {
		var header metadata.MD
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		resp, err := cli.Echo(cctx, &ecosystemv1.EchoRequest{Message: fmt.Sprintf("lb-%d", i)}, grpc.Header(&header))
		cancel()
		must(err)
		id := resp.InstanceId
		if v := header.Get("x-instance-id"); len(v) > 0 {
			id = v[0]
		}
		seen[id]++
		log.Printf("[lb] hit instance=%s", id)
	}
	log.Printf("[lb] distribution=%v", seen)
	if len(seen) < 2 {
		log.Printf("[lb] WARN: expected >=2 instances; start multiple servers and pass -backends")
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
