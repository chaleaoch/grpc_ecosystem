package auth

import (
	"context"

	"google.golang.org/grpc/credentials"
)

type Bearer struct {
	Token string
}

func (b Bearer) GetRequestMetadata(ctx context.Context, uri ...string) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer " + b.Token}, nil
}

func (b Bearer) RequireTransportSecurity() bool { return false }

var _ credentials.PerRPCCredentials = Bearer{}
