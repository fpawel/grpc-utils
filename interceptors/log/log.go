package log

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
)

// Log глобальный логгер пакета. По умолчанию grpc logging отключено
var Log = slog.New(slog.DiscardHandler)

// wrappedStream оборачивает grpc.ClientStream, переопределяя методы SendMsg и RecvMsg,
// чтобы логировать отправку и получение сообщений в клиентских gRPC потоках.
type wrappedStream struct {
	grpc.ClientStream
	method string
}

// SendMsg логирует отправку сообщения в поток.
// Включает информацию о методе, продолжительности отправки и ошибке (если она произошла).
func (s wrappedStream) SendMsg(m any) error {
	start := time.Now()
	err := s.ClientStream.SendMsg(m)
	logger := newLoggerWithTraceIDAndMethod(s.Context(), s.method)

	logRequest(logger, s.method, m, start, true, err)
	return err
}

// RecvMsg логирует получение сообщения из потока.
// Включает информацию о методе, продолжительности получения и ошибке (если она произошла).
func (s wrappedStream) RecvMsg(m any) error {
	start := time.Now()
	err := s.ClientStream.RecvMsg(m)
	logger := newLoggerWithTraceIDAndMethod(s.Context(), s.method)

	logResponse(logger, s.method, m, start, true, err)
	return err
}

// UnaryClientInterceptor — клиентский gRPC-интерцептор для унарных вызовов (Unary).
// Логирует отправку запроса и получение ответа, включая продолжительность вызова и ошибку.
func UnaryClientInterceptor(
	ctx context.Context,
	method string,
	req, reply any,
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	start := time.Now()
	logger := newLoggerWithTraceIDAndMethod(ctx, method)

	logRequest(logger, method, req, start, false, nil)

	err := invoker(ctx, method, req, reply, cc, opts...)
	logResponse(logger, method, reply, start, false, err)
	return err
}

// StreamClientInterceptor — клиентский gRPC-интерцептор для стриминговых вызовов.
// Логирует открытие потока, а при ошибке создания потока — логирует ошибку.
// Оборачивает поток в wrappedStream для последующего логирования SendMsg и RecvMsg.
func StreamClientInterceptor(
	ctx context.Context,
	desc *grpc.StreamDesc,
	cc *grpc.ClientConn,
	method string,
	streamer grpc.Streamer,
	opts ...grpc.CallOption,
) (grpc.ClientStream, error) {
	start := time.Now()
	logger := newLoggerWithTraceIDAndMethod(ctx, method)

	logger.Debug("gRPC: stream opened")

	stream, err := streamer(ctx, desc, cc, method, opts...)
	if err != nil {
		logResponse(logger, method, nil, start, true, err)
		return nil, err
	}

	return wrappedStream{
		ClientStream: stream,
		method:       method,
	}, nil
}
