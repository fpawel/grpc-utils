package log

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/fpawel/slogx/slogtest"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// dummyClientStream — мок-реализация grpc.ClientStream
type dummyClientStream struct {
	grpc.ClientStream
	sendErr error
	recvErr error
}

func (d *dummyClientStream) SendMsg(m any) error {
	return d.sendErr
}

func (d *dummyClientStream) RecvMsg(m any) error {
	return d.recvErr
}

func (d *dummyClientStream) Context() context.Context {
	return context.Background()
}

func TestUnaryClientInterceptor_Success(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	oldLogger := logDefaultSwap(logger)
	defer oldLogger()

	ctx := context.Background()
	req := "request"
	resp := new(string)

	err := UnaryClientInterceptor(ctx, "/svc.Method", req, resp, nil,
		func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			*(reply.(*string)) = "response"
			return nil
		})

	assert.NoError(t, err)
	assert.Equal(t, 2, len(observed.Logs())) // logRequest + logResponse

	assert.Equal(t, "gRPC: request", observed.Logs()[0].Message)
	assert.Equal(t, "gRPC: response", observed.Logs()[1].Message)
}

func TestUnaryClientInterceptor_Error(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	oldLogger := logDefaultSwap(logger)
	defer oldLogger()

	req := "input"
	resp := new(string)
	ctx := context.Background()

	invokerErr := errors.New("call failed")
	err := UnaryClientInterceptor(ctx, "/svc.Failure", req, resp, nil,
		func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			return invokerErr
		})

	assert.ErrorIs(t, err, invokerErr)
	assert.Equal(t, 2, len(observed.Logs()))
	assert.Equal(t, "gRPC: request", observed.Logs()[0].Message)
	assert.Equal(t, "gRPC: unary call failed", observed.Logs()[1].Message)
}

func TestStreamClientInterceptor_OpenError(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	oldLogger := logDefaultSwap(logger)
	defer oldLogger()

	openErr := errors.New("cannot open stream")
	ctx := context.Background()

	_, err := StreamClientInterceptor(ctx, &grpc.StreamDesc{ClientStreams: true}, nil, "/svc.Stream",
		func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			return nil, openErr
		})

	assert.ErrorIs(t, err, openErr)
	assert.Equal(t, 2, len(observed.Logs())) // stream opened + unary call failed
	assert.Equal(t, "gRPC: stream opened", observed.Logs()[0].Message)
	assert.Equal(t, "gRPC: stream call failed", observed.Logs()[1].Message)
}

func TestStreamClientInterceptor_SendRecv(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	oldLogger := logDefaultSwap(logger)
	defer oldLogger()

	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs())
	dcs := &dummyClientStream{}
	stream, err := StreamClientInterceptor(ctx, &grpc.StreamDesc{ClientStreams: true}, nil, "/svc.Stream",
		func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			return dcs, nil
		})
	assert.NoError(t, err)

	wrapped := stream.(wrappedStream)

	// тест SendMsg
	err = wrapped.SendMsg("data")
	assert.NoError(t, err)

	// тест RecvMsg
	err = wrapped.RecvMsg("data")
	assert.NoError(t, err)

	msgs := observed.Logs()
	assert.Equal(t, 3, len(msgs)) // opened, send, recv

	assert.Equal(t, "gRPC: stream opened", msgs[0].Message)
	assert.Equal(t, "gRPC: stream send", msgs[1].Message)
	assert.Equal(t, "gRPC: stream recv", msgs[2].Message)
}

func TestStreamClientInterceptor_SendRecvWithErrors(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	oldLogger := logDefaultSwap(logger)
	defer oldLogger()

	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs())
	dcs := &dummyClientStream{
		sendErr: errors.New("send error"),
		recvErr: io.EOF,
	}

	stream, err := StreamClientInterceptor(ctx, &grpc.StreamDesc{ClientStreams: true}, nil, "/svc.Stream",
		func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			return dcs, nil
		})
	assert.NoError(t, err)

	wrapped := stream.(wrappedStream)

	_ = wrapped.SendMsg("msg")
	_ = wrapped.RecvMsg("msg")

	entries := observed.Logs()
	assert.Equal(t, 3, len(entries)) // opened + send error + recv EOF

	assert.Equal(t, "gRPC: stream send failed", entries[1].Message)
	assert.Equal(t, "gRPC: stream recv EOF (normal end)", entries[2].Message)
}

// logDefaultSwap временно подменяет глобальный логгер и возвращает функцию для отката
func logDefaultSwap(newLogger *slog.Logger) func() {
	prev := slog.Default()
	slog.SetDefault(newLogger)
	return func() {
		slog.SetDefault(prev)
	}
}
