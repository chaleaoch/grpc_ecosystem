package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"buf.build/go/protovalidate"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	channelzservice "google.golang.org/grpc/channelz/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding/gzip"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
	"github.com/chaleaoch/grpc_ecosystem/internal/codec"
	"github.com/chaleaoch/grpc_ecosystem/internal/interceptors"
	"github.com/chaleaoch/grpc_ecosystem/internal/otelsetup"
	"github.com/chaleaoch/grpc_ecosystem/internal/ratelimit"
	"github.com/chaleaoch/grpc_ecosystem/internal/service"
	validatex "github.com/chaleaoch/grpc_ecosystem/internal/validate"
)

func main() {
	grpcAddr := flag.String("grpc-addr", ":50051", "gRPC listen address")
	metricsAddr := flag.String("metrics-addr", ":9090", "Prometheus /metrics")
	id := flag.String("id", "eco-1", "instance id")
	token := flag.String("token", "eco-secret", "bearer token")
	rps := flag.Float64("rps", 100, "rate limit (requests/sec)")
	traceStdout := flag.Bool("trace-stdout", false, "print OpenTelemetry spans to stdout")
	flag.Parse()

	_ = gzip.Name
	codec.RegisterFlate()

	metricsHandler, shutdownOTel, err := otelsetup.Init("grpc-ecosystem-server", *traceStdout)
	if err != nil {
		log.Fatalf("otel: %v", err)
	}
	defer func() { _ = shutdownOTel(context.Background()) }()

	go func() {
		root := http.NewServeMux()
		root.Handle("/", metricsHandler)
		root.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		log.Printf("metrics listening on %s (/metrics)", *metricsAddr)
		if err := http.ListenAndServe(*metricsAddr, root); err != nil {
			log.Printf("metrics server: %v", err)
		}
	}()

	validator, err := protovalidate.New()
	if err != nil {
		log.Fatalf("protovalidate: %v", err)
	}

	public := map[string]struct{}{} // /grpc.* 已在拦截器放行；业务方法全需 token

	lim := ratelimit.New(rate.Limit(*rps), int(*rps)+10)

	gs := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.MaxRecvMsgSize(4<<20),
		grpc.MaxSendMsgSize(4<<20),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle: 5 * time.Minute,
			Time:              30 * time.Second,
			Timeout:           5 * time.Second,
		}),
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecovery(),
			interceptors.UnaryLogging(),
			lim.Unary(),
			interceptors.UnaryAuth(*token, public),
			validatex.Unary(validator),
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamAuth(*token, public),
		),
	)

	eco := service.New(*id)
	ecosystemv1.RegisterEcoServiceServer(gs, eco)

	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	hs.SetServingStatus("ecosystem.v1.EcoService", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(gs, hs)

	reflection.Register(gs)
	channelzservice.RegisterChannelzServiceToServer(gs)

	lis, err := net.Listen("tcp", *grpcAddr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	go func() {
		log.Printf("gRPC listening on %s id=%s", *grpcAddr, *id)
		if err := gs.Serve(lis); err != nil && status.Code(err) != codes.Canceled {
			log.Printf("serve: %v", err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	log.Printf("graceful stop...")
	gs.GracefulStop()
}
