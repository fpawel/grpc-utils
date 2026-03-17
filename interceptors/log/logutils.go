// Package log предоставляет утилиты для логирования gRPC-запросов и ответов.
// Используется в интерцепторах для добавления контекста, времени выполнения,
// статуса, а также фильтрации секретных данных.
package log

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/fpawel/grpc-utils/errcode"
	"github.com/fpawel/grpc-utils/logproto"
	"github.com/fpawel/grpc-utils/metadata/traceid"
	"google.golang.org/grpc/status"
)

// methodsWithSecrets — список методов, чьи данные не должны полностью отображаться в логах.
// Например, логин или пароль не должны быть видны напрямую.
var methodsWithSecrets = map[string]bool{
	"/cox.v1.Authentication/Login":  true,
	"/cox.v1.Authentication/Logout": true,
}

// isMethodWithSecrets проверяет, является ли текущий gRPC-метод чувствительным к логированию.
func isMethodWithSecrets(method string) bool {
	return methodsWithSecrets[method]
}

// newLoggerWithTraceIDAndMethod создаёт новый SugaredLogger с дополнительными полями:
// - method: имя метода (укороченное)
// - trace_id: идентификатор трассировки из контекста
func newLoggerWithTraceIDAndMethod(ctx context.Context, method string) *slog.Logger {
	return slog.Default().With("method", shortenMethodName(method), traceid.ClientRequestID, traceid.FromOutgoingContext(ctx))
}

// logRequest записывает информацию о gRPC-запросе в лог.
// Включает:
// - Метод
// - Тело запроса (с маскировкой секретов, если нужно)
// - Время выполнения
// - Информация об ошибках при потоковой передаче
func logRequest(logger *slog.Logger, method string, msg any, start time.Time, isStream bool, sendErr error) {
	isSecret := isMethodWithSecrets(method)
	msgField := logproto.JsonifyProtoForLogging(msg, isSecret)
	entry := logger.With("request", msgField, "duration_ms", time.Since(start).Milliseconds())

	switch {
	case isStream && sendErr != nil:
		entry.Error("gRPC: stream send failed", "error", sendErr)
	case isStream:
		entry.Debug("gRPC: stream send")
	default:
		entry.Debug("gRPC: request")
	}
}

// logResponse записывает информацию о gRPC-ответе в лог.
// Включает:
// - Тело ответа (с маскировкой, если требуется)
// - Статус ответа
// - Информацию о завершении потока
// - Возможные ошибки
func logResponse(logger *slog.Logger, method string, reply any, start time.Time, isStream bool, err error) {
	entry := logger.With("duration_ms", time.Since(start).Milliseconds())
	entry = enrichLoggerWithStatus(entry, err)

	switch {
	case errors.Is(err, io.EOF):
		entry.Debug("gRPC: stream recv EOF (normal end)")
	case err == nil:
		msg := "gRPC: response"
		if isStream {
			msg = "gRPC: stream recv"
		}
		entry.Debug(msg, "response", logproto.JsonifyProtoForLogging(reply, isMethodWithSecrets(method)))
	default:
		logFailure(entry, err, isStream)
	}
}

// enrichLoggerWithStatus добавляет в лог информацию о gRPC-статусе, если он доступен.
// Это включает:
// - Код статуса (int32)
// - Сообщение об ошибке
// - Подробности (details)
func enrichLoggerWithStatus(logger *slog.Logger, err error) *slog.Logger {
	st, ok := status.FromError(err)
	if !ok {
		return logger
	}
	m := map[string]any{}
	if st.Code() != 0 {
		m["code"] = st.Code()
	}
	if st.Message() != "" {
		m["message"] = st.Message()
	}
	if len(st.Details()) != 0 {
		m["details"] = st.Details()
	}
	if len(m) == 0 {
		return logger
	}
	return logger.With("status", m)
}

// logFailure логирует ошибку в зависимости от её типа и способа вызова (унарный или потоковой).
func logFailure(logger *slog.Logger, err error, isStream bool) {
	if e := errcode.Unwrap(err); e.Wrapped() {
		logger.Debug("gRPC: failed with wrapped error", "error", e)
		return
	}
	if isStream {
		logger.Error("gRPC: stream call failed", "error", err)
	} else {
		logger.Error("gRPC: unary call failed", "error", err)
	}
}

// shortenMethodName упрощает имя метода для удобного отображения в логах.
// Например:
// "/cox.v1.Authentication/Login" → "Authentication/Login"
func shortenMethodName(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) < 3 {
		return path
	}
	fullService := parts[1]
	method := parts[2]

	serviceParts := strings.Split(fullService, ".")
	serviceName := serviceParts[len(serviceParts)-1]

	return fmt.Sprintf("%s/%s", serviceName, method)
}
