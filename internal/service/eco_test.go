package service_test

import (
	"context"
	"net"
	"testing"

	"buf.build/go/protovalidate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
	"github.com/chaleaoch/grpc_ecosystem/internal/service"
	validatex "github.com/chaleaoch/grpc_ecosystem/internal/validate"
)

func TestEchoAndValidate(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	v, err := protovalidate.New()
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer(grpc.UnaryInterceptor(validatex.Unary(v)))
	ecosystemv1.RegisterEcoServiceServer(gs, service.New("test"))
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	cli := ecosystemv1.NewEcoServiceClient(conn)
	_, err = cli.Echo(context.Background(), &ecosystemv1.EchoRequest{Message: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}

	resp, err := cli.Echo(context.Background(), &ecosystemv1.EchoRequest{Message: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message != "ok" || resp.InstanceId != "test" {
		t.Fatalf("unexpected resp: %+v", resp)
	}
}
