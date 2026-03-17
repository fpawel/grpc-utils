package traceid

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fpawel/grpc-utils/metadata/traceid"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Проверяем, что trace-id добавляется в metadata и попадает в ошибку
func TestUnaryClientInterceptor_AppendsTraceIDToError(t *testing.T) {
	var receivedMD metadata.MD

	// мок-инвокер возвращает ошибку
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		// сохраняем metadata
		receivedMD, _ = metadata.FromOutgoingContext(ctx)
		return errors.New("some error")
	}

	err := UnaryClientInterceptor(context.Background(), "/test", nil, nil, nil, invoker)
	assert.Error(t, err)

	// Проверяем наличие trace-id в metadata
	traceIDs := receivedMD.Get(traceid.ClientRequestID)
	assert.NotEmpty(t, traceIDs)
	assert.NotEmpty(t, traceIDs[0])

	// Проверяем, что ошибка содержит trace-id
	assert.Contains(t, err.Error(), traceIDs[0])
}

// Проверка: если ошибка nil, traceid не должен оборачиваться
func TestUnaryClientInterceptor_NoError_NoWrap(t *testing.T) {
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		return nil
	}

	err := UnaryClientInterceptor(context.Background(), "/test", nil, nil, nil, invoker)
	assert.NoError(t, err)
}

// Проверка обёртки ошибок в stream interceptor
func TestStreamClientInterceptor_WrapsErrorWithTraceID(t *testing.T) {
	// Мок streamer, возвращающий ошибку
	streamer := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return nil, errors.New("stream failure")
	}

	_, err := StreamClientInterceptor(context.Background(), &grpc.StreamDesc{}, nil, "/test", streamer)
	assert.Error(t, err)

	// Убедимся, что trace-id действительно попал в ошибку
	assert.True(t, strings.Contains(err.Error(), "trace-id"))
}

// Проверка, что wrappedStream оборачивает ошибки в SendMsg и RecvMsg
type mockClientStream struct {
	grpc.ClientStream
	sendErr error
	recvErr error
}

func (m *mockClientStream) SendMsg(interface{}) error { return m.sendErr }
func (m *mockClientStream) RecvMsg(interface{}) error { return m.recvErr }

func TestWrappedStream_WrapsSendRecvErrors(t *testing.T) {
	traceID := "abc-123"
	stream := wrapStream(traceID, &mockClientStream{
		sendErr: errors.New("send failed"),
		recvErr: errors.New("recv failed"),
	})

	err := stream.SendMsg(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "send failed")
	assert.Contains(t, err.Error(), traceID)

	err = stream.RecvMsg(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "recv failed")
	assert.Contains(t, err.Error(), traceID)
}

func wrapStream(traceID string, base grpc.ClientStream) grpc.ClientStream {
	return &struct {
		wrappedStream
	}{
		wrappedStream{
			ClientStream: base,
			traceID:      traceID,
		},
	}
}
