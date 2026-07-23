package service

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	ecosystemv1 "github.com/chaleaoch/grpc_ecosystem/gen/ecosystem/v1"
)

type EcoServer struct {
	ecosystemv1.UnimplementedEcoServiceServer
	InstanceID string

	mu    sync.Mutex
	items map[string]*ecosystemv1.Item
	seq   atomic.Uint64
}

func New(instanceID string) *EcoServer {
	if instanceID == "" {
		instanceID = "eco-1"
	}
	return &EcoServer{
		InstanceID: instanceID,
		items:      make(map[string]*ecosystemv1.Item),
	}
}

func (s *EcoServer) Echo(ctx context.Context, req *ecosystemv1.EchoRequest) (*ecosystemv1.EchoResponse, error) {
	if req.GetFail() {
		return nil, status.Error(codes.Unavailable, "forced unavailable for retry demo")
	}
	_ = grpc.SetHeader(ctx, metadata.Pairs("x-instance-id", s.InstanceID))
	return &ecosystemv1.EchoResponse{
		Message:    req.GetMessage(),
		InstanceId: s.InstanceID,
		At:         timestamppb.Now(),
	}, nil
}

func (s *EcoServer) GetItem(ctx context.Context, req *ecosystemv1.GetItemRequest) (*ecosystemv1.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[req.GetId()]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "item %q not found", req.GetId())
	}
	return item, nil
}

func (s *EcoServer) CreateItem(ctx context.Context, req *ecosystemv1.CreateItemRequest) (*ecosystemv1.Item, error) {
	id := fmt.Sprintf("item-%d", s.seq.Add(1))
	item := &ecosystemv1.Item{
		Id:        id,
		Name:      req.GetName(),
		Quantity:  req.GetQuantity(),
		CreatedAt: timestamppb.Now(),
	}
	s.mu.Lock()
	s.items[id] = item
	s.mu.Unlock()
	return item, nil
}

func (s *EcoServer) ServerStream(req *ecosystemv1.StreamRequest, stream ecosystemv1.EcoService_ServerStreamServer) error {
	for i := int32(1); i <= req.GetCount(); i++ {
		if err := stream.Send(&ecosystemv1.StreamChunk{
			Seq:     i,
			Payload: fmt.Sprintf("chunk-%d", i),
		}); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func (s *EcoServer) ClientStream(stream ecosystemv1.EcoService_ClientStreamServer) error {
	var n int32
	for {
		_, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&ecosystemv1.StreamSummary{Received: n})
		}
		if err != nil {
			return err
		}
		n++
	}
}

func (s *EcoServer) BidiChat(stream ecosystemv1.EcoService_BidiChatServer) error {
	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := stream.Send(&ecosystemv1.ChatMessage{
			From: s.InstanceID,
			Text: "echo: " + msg.GetText(),
		}); err != nil {
			return err
		}
	}
}
