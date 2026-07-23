package resolver

import (
	"strings"

	"google.golang.org/grpc/resolver"
)

const Scheme = "eco"

func init() {
	resolver.Register(&builder{})
}

type builder struct{}

func (b *builder) Scheme() string { return Scheme }

func (b *builder) Build(target resolver.Target, cc resolver.ClientConn, _ resolver.BuildOptions) (resolver.Resolver, error) {
	endpoint := target.Endpoint()
	if endpoint == "" {
		endpoint = target.URL.Path
		endpoint = strings.TrimPrefix(endpoint, "/")
	}
	addrs := make([]resolver.Address, 0)
	for _, part := range strings.Split(endpoint, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		addrs = append(addrs, resolver.Address{Addr: part})
	}
	_ = cc.UpdateState(resolver.State{Addresses: addrs})
	return &nop{}, nil
}

type nop struct{}

func (*nop) ResolveNow(resolver.ResolveNowOptions) {}
func (*nop) Close()                                 {}
