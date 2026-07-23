package ratelimit

import (
	"context"
	"sync"

	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Limiter 简单全局限流（演示用）；生产一般按用户/方法拆分。
type Limiter struct {
	mu sync.Mutex
	l  *rate.Limiter
}

func New(r rate.Limit, burst int) *Limiter {
	return &Limiter{l: rate.NewLimiter(r, burst)}
}

func (lim *Limiter) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		lim.mu.Lock()
		ok := lim.l.Allow()
		lim.mu.Unlock()
		if !ok {
			return nil, status.Error(codes.ResourceExhausted, "rate limited")
		}
		return handler(ctx, req)
	}
}
