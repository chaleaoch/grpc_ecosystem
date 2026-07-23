package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/encoding/protojson"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
	"github.com/chaleaoch/grpc_ecosystem/internal/auth"
)

func main() {
	grpcAddr := flag.String("grpc-addr", "127.0.0.1:50051", "upstream gRPC")
	httpAddr := flag.String("http-addr", ":8080", "HTTP gateway listen")
	token := flag.String("token", "eco-secret", "bearer token injected to upstream")
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := grpc.NewClient(
		*grpcAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(auth.Bearer{Token: *token}),
	)
	if err != nil {
		log.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	mux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
			MarshalOptions: protojson.MarshalOptions{
				EmitUnpopulated: false,
				UseProtoNames:   true,
			},
			UnmarshalOptions: protojson.UnmarshalOptions{
				DiscardUnknown: true,
			},
		}),
	)
	if err := ecosystemv1.RegisterEcoServiceHandler(ctx, mux, conn); err != nil {
		log.Fatalf("register gateway: %v", err)
	}

	root := http.NewServeMux()
	root.Handle("/", mux)
	root.HandleFunc("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "gen/ecosystem.swagger.json")
	})
	root.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:              *httpAddr,
		Handler:           withCORS(root),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("gateway HTTP on %s -> gRPC %s", *httpAddr, *grpcAddr)
		log.Printf("try: curl -s http://127.0.0.1%s/v1/echo -H 'content-type: application/json' -d '{\"message\":\"hi\"}'", *httpAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	_ = srv.Shutdown(context.Background())
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, x-grpc-web, x-user-agent")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
