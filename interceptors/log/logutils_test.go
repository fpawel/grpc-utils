package log

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/fpawel/grpc-utils/logproto"
	"github.com/fpawel/grpc-utils/metadata/traceid"
	"github.com/fpawel/slogx/slogtest"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// getFieldInterfaceValue ищет поле с заданным ключом в списке zap-полей
// и возвращает значение поля Interface и флаг, найдено ли поле.
//
// Полезно для получения сериализованных protobuf-сообщений или объектов произвольного типа,
// сохранённых через zap.Any() или zap.Reflect().
func getFieldInterfaceValue(fields []slog.Attr, key string) (any, bool) {
	for _, f := range fields {
		if f.Key == key {
			return f.Value.Any(), true
		}
	}
	return nil, false
}

// getFieldStringValue ищет поле с заданным ключом в списке zap-полей
// и возвращает значение поля String и флаг, найдено ли поле.
//
// Подходит только для полей, записанных как zap.String().
func getFieldStringValue(fields []slog.Attr, key string) (string, bool) {
	for _, f := range fields {
		if f.Key == key {
			return f.Value.String(), true
		}
	}
	return "", false
}

func TestLogRequest_Unary_LogOutput(t *testing.T) {
	log, observed := slogtest.NewTestLogger(t)
	start := time.Now().Add(-42 * time.Millisecond)

	logRequest(log, "/test/Method", &logproto.TestMessage{Name: "test_name"}, start, false, nil)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: request", entry.Message)

	reqVal, ok := getFieldInterfaceValue(entry.Attrs, "request")
	assert.True(t, ok, "request field must exist in log context")
	if !ok || reqVal == nil {
		t.Fatalf("request field is missing or nil")
	}

	reqMsg, ok := reqVal.(logproto.Entry)
	if !ok {
		t.Fatalf("request field has wrong type %T, expected logproto.Entry", reqVal)
	}
	assert.Equal(t, map[string]any{"name": "test_name"}, reqMsg.Body)

	_, ok = getFieldInterfaceValue(entry.Attrs, "duration_ms")
	assert.True(t, ok, "duration_ms field must exist")
}

func TestLogRequest_StreamSendFailure_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	start := time.Now().Add(-5 * time.Millisecond)

	sendErr := errors.New("broken pipe")
	logRequest(logger, "/test/Stream", "data", start, true, sendErr)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: stream send failed", entry.Message)

	errVal, ok := getFieldInterfaceValue(entry.Attrs, "error")
	assert.True(t, ok)
	assert.ErrorIs(t, errVal.(error), sendErr)
}

func TestLogResponse_SuccessUnary_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	start := time.Now().Add(-10 * time.Millisecond)

	resp := &logproto.TestMessage{Name: "test_ok"}
	logResponse(logger, "/test/Method", resp, start, false, nil)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: response", entry.Message)

	respVal, ok := getFieldInterfaceValue(entry.Attrs, "response")
	assert.True(t, ok)
	assert.Equal(t, logproto.Entry{
		Size: "9 B",
		Body: map[string]any{
			"name": "test_ok",
		},
	}, respVal)

	_, ok = getFieldInterfaceValue(entry.Attrs, "duration_ms")
	assert.True(t, ok)

	// Проверяем статус (должен быть без ошибки)
	statusVal, ok := getFieldInterfaceValue(entry.Attrs, "status")
	assert.False(t, ok)
	assert.Nil(t, statusVal)
}

func TestLogResponse_StreamEOF_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	start := time.Now().Add(-10 * time.Millisecond)

	logResponse(logger, "/test/Method", nil, start, true, io.EOF)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: stream recv EOF (normal end)", entry.Message)
}

func TestLogResponse_Error_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	start := time.Now().Add(-10 * time.Millisecond)
	err := status.Error(codes.PermissionDenied, "denied")

	logResponse(logger, "/test/Method", nil, start, false, err)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: unary call failed", entry.Message)

	errVal, ok := getFieldInterfaceValue(entry.Attrs, "error")
	assert.True(t, ok)
	assert.ErrorIs(t, errVal.(error), err)

	statusVal, ok := getFieldInterfaceValue(entry.Attrs, "status")
	assert.True(t, ok)

	statusMap, ok := statusVal.(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, codes.PermissionDenied, statusMap["code"])
	assert.Equal(t, "denied", statusMap["message"])
}

func TestEnrichLoggerWithStatus_GRPCError(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	st := status.New(codes.InvalidArgument, "bad request")

	enriched := enrichLoggerWithStatus(logger, st.Err())
	enriched.Debug("check status")

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]

	statusVal, ok := getFieldInterfaceValue(entry.Attrs, "status")
	assert.True(t, ok)
	statusMap, ok := statusVal.(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, codes.InvalidArgument, statusMap["code"])
	assert.Equal(t, "bad request", statusMap["message"])
}

func TestEnrichLoggerWithStatus_NonGRPCError_NoChange(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)

	enriched := enrichLoggerWithStatus(logger, errors.New("not grpc"))
	enriched.Debug("should not have status")

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]

	_, ok := getFieldInterfaceValue(entry.Attrs, "status")
	assert.False(t, ok)
}

func TestLogFailure_RegularUnaryError_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)

	err := errors.New("boom")
	logFailure(logger, err, false)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: unary call failed", entry.Message)

	errVal, ok := getFieldInterfaceValue(entry.Attrs, "error")
	assert.True(t, ok)
	assert.ErrorIs(t, errVal.(error), err)
}

func TestLogFailure_StreamError_LogOutput(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)

	err := errors.New("stream broken")
	logFailure(logger, err, true)

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]
	assert.Equal(t, "gRPC: stream call failed", entry.Message)

	errVal, ok := getFieldInterfaceValue(entry.Attrs, "error")
	assert.True(t, ok)
	assert.ErrorIs(t, errVal.(error), err)
}

func TestNewLoggerWithTraceIDAndMethod_Content(t *testing.T) {
	globalLog := slog.Default()
	defer func() {
		slog.SetDefault(globalLog)
	}()
	baseLogger, observed := slogtest.NewTestLogger(t)
	slog.SetDefault(baseLogger)

	ctx := traceid.ToOutgoingContext(context.Background())
	traceID := traceid.FromOutgoingContext(ctx)
	logger := newLoggerWithTraceIDAndMethod(ctx, "/pkg.service.Example/Foo")

	logger.Info("call started")

	assert.Equal(t, 1, len(observed.Logs()))
	entry := observed.Logs()[0]

	traceIDVal, ok := getFieldStringValue(entry.Attrs, traceid.ClientRequestID)
	assert.True(t, ok)
	assert.Equal(t, traceID, traceIDVal)

	methodVal, ok := getFieldStringValue(entry.Attrs, "method")
	assert.True(t, ok)
	assert.Equal(t, "Example/Foo", methodVal)
}

func TestIsMethodWithSecrets(t *testing.T) {
	assert.True(t, isMethodWithSecrets("/cox.v1.Authentication/Login"))
	assert.True(t, isMethodWithSecrets("/cox.v1.Authentication/Logout"))
	assert.False(t, isMethodWithSecrets("/cox.v1.DataService/Export"))
}

func Test_shortenMethodName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{input: "/backup.briseis.v1.Briseis/RestoreEntityToTenant", expected: "Briseis/RestoreEntityToTenant"},
		{input: "/backup.boreas.v1.Boreas/GetMailboxFolders", expected: "Boreas/GetMailboxFolders"},
		{input: "/some.other.v1.Name/MethodName", expected: "Name/MethodName"},
		{input: "/Name/MethodName", expected: "Name/MethodName"},
		{input: "/invalid format", expected: "/invalid format"},
		{input: "invalid format", expected: "invalid format"},
		{input: "", expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := shortenMethodName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
