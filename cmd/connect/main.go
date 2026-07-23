package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
	"github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1/ecosystemv1connect"
	"github.com/chaleaoch/grpc_ecosystem/internal/service"
)

// Connect 适配：把已有 gRPC 实现挂到 Connect HTTP 上（同一业务，双协议）。
type connectAdapter struct {
	inner *service.EcoServer
}

func (a connectAdapter) Echo(ctx context.Context, req *connect.Request[ecosystemv1.EchoRequest]) (*connect.Response[ecosystemv1.EchoResponse], error) {
	out, err := a.inner.Echo(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (a connectAdapter) GetItem(ctx context.Context, req *connect.Request[ecosystemv1.GetItemRequest]) (*connect.Response[ecosystemv1.Item], error) {
	out, err := a.inner.GetItem(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (a connectAdapter) CreateItem(ctx context.Context, req *connect.Request[ecosystemv1.CreateItemRequest]) (*connect.Response[ecosystemv1.Item], error) {
	out, err := a.inner.CreateItem(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (a connectAdapter) ServerStream(ctx context.Context, req *connect.Request[ecosystemv1.StreamRequest], stream *connect.ServerStream[ecosystemv1.StreamChunk]) error {
	// Connect streaming API 与 gRPC ServerStream 不同；这里用简单循环模拟。
	for i := int32(1); i <= req.Msg.GetCount(); i++ {
		if err := stream.Send(&ecosystemv1.StreamChunk{Seq: i, Payload: "connect-chunk"}); err != nil {
			return err
		}
	}
	return nil
}

func (a connectAdapter) ClientStream(ctx context.Context, stream *connect.ClientStream[ecosystemv1.StreamChunk]) (*connect.Response[ecosystemv1.StreamSummary], error) {
	var n int32
	for stream.Receive() {
		n++
	}
	if err := stream.Err(); err != nil {
		return nil, err
	}
	return connect.NewResponse(&ecosystemv1.StreamSummary{Received: n}), nil
}

func (a connectAdapter) BidiChat(ctx context.Context, stream *connect.BidiStream[ecosystemv1.ChatMessage, ecosystemv1.ChatMessage]) error {
	for {
		msg, err := stream.Receive()
		if err != nil {
			return nil
		}
		if err := stream.Send(&ecosystemv1.ChatMessage{From: a.inner.InstanceID, Text: "echo: " + msg.GetText()}); err != nil {
			return err
		}
	}
}

func main() {
	addr := flag.String("addr", ":8082", "Connect HTTP listen")
	id := flag.String("id", "eco-connect", "instance id")
	token := flag.String("token", "eco-secret", "bearer token")
	flag.Parse()

	svc := connectAdapter{inner: service.New(*id)}
	path, handler := ecosystemv1connect.NewEcoServiceHandler(svc, connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			authz := req.Header().Get("Authorization")
			if !strings.HasPrefix(authz, "Bearer ") || strings.TrimPrefix(authz, "Bearer ") != *token {
				return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid bearer token"))
			}
			return next(ctx, req)
		}
	})))

	mux := http.NewServeMux()
	mux.Handle(path, handler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           h2c.NewHandler(mux, &http2.Server{}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("Connect listening on %s (JSON/ proto over HTTP)", *addr)
		log.Printf("try: curl -s --http1.1 http://127.0.0.1%s/ecosystem.v1.EcoService/Echo -H 'content-type: application/json' -H 'authorization: Bearer %s' -d '{\"message\":\"connect\"}'", *addr, *token)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	_ = srv.Shutdown(context.Background())
}
