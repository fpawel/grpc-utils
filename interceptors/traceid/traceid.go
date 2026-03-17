package traceid

import (
	"context"
	"fmt"

	"github.com/fpawel/grpc-utils/metadata/traceid"
	"google.golang.org/grpc"
)

type (
	wrappedStream struct {
		traceID string
		grpc.ClientStream
	}
)

func wrapErrTraceID(err error, traceID string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w trace-id %s", err, traceID)
}

func (s wrappedStream) SendMsg(m any) error {
	err := s.ClientStream.SendMsg(m)
	return wrapErrTraceID(err, s.traceID)
}

func (s wrappedStream) RecvMsg(m any) error {
	err := s.ClientStream.RecvMsg(m)
	return wrapErrTraceID(err, s.traceID)
}

func UnaryClientInterceptor(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	ctx = traceid.ToOutgoingContext(ctx)
	err := invoker(ctx, method, req, reply, cc, opts...)
	return wrapErrTraceID(err, traceid.FromOutgoingContext(ctx))
}

func StreamClientInterceptor(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	ctx = traceid.ToOutgoingContext(ctx)
	stream, err := streamer(ctx, desc, cc, method, opts...)
	traceID := traceid.FromOutgoingContext(ctx)
	return wrappedStream{
		ClientStream: stream,
		traceID:      traceID,
	}, wrapErrTraceID(err, traceID)
}
