// Package logproto предоставляет инструменты для безопасного логирования protobuf-сообщений в формате JSON.
// Он учитывает размер сериализованного JSON, подавляет ненужные или бинарные поля и фильтрует неинформативные данные.
package logproto

import (
	"bytes"
	"encoding/base64"
	jsonstd "encoding/json"
	"fmt"

	"github.com/dustin/go-humanize"
	jsoniter "github.com/json-iterator/go"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// json — это jsoniter с конфигурацией, совместимой со стандартной библиотекой.
// Он быстрее, чем encoding/json, и поддерживает те же семантики.
var json = jsoniter.ConfigCompatibleWithStandardLibrary

// maxLogSizeBytes ограничивает допустимый размер сериализованного JSON.
// Если превышен, тело сообщения не включается в лог.
const maxLogSizeBytes = 4096

// Entry представляет результат логирования protobuf-сообщения.
// Он включает размер, тело (если не подавлено), ошибки и метку усечения.
type Entry struct {
	Size        string `json:"size"`                   // Человекочитаемый размер исходного proto-сообщения (например, "4.5 KB")
	Body        any    `json:"body,omitempty"`         // JSON-представление сообщения или {_log_note: "[truncated]"} если тело не включено
	Err         string `json:"error,omitempty"`        // Текст ошибки при сериализации
	TruncatedAt int    `json:"truncated_at,omitempty"` // Фактический размер JSON, если он был усечён
}

// JsonifyProtoForLogging сериализует protobuf-сообщение в JSON-вид, пригодный для логирования.
//
//   - проверяет тип входных данных (proto.Message);
//   - сериализует сообщение в JSON, используя protojson;
//   - фильтрует "мусорные" поля (например, base64-строки, пустые строки/объекты);
//   - усекает тело, если его размер превышает maxLogSizeBytes.
//
// suppressBody отключает сериализацию тела (например, для чувствительных данных).
func JsonifyProtoForLogging(m any, suppressBody bool) Entry {
	pm, ok := m.(proto.Message)
	if !ok {
		return Entry{
			Err: fmt.Sprintf(" input %T is not a proto.Message", m), // Возвращаем ошибку
		}
	}

	entry := Entry{
		Size: humanize.Bytes(uint64(proto.Size(pm))), // Вычисляем размер исходного proto-сообщения
	}

	if suppressBody {
		// Если тело подавлено — возвращаем только размер
		return entry
	}

	// Сериализуем proto-сообщение в JSON с именами из схемы
	jsonBytes, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(pm)
	if err != nil {
		entry.Err = "protojson marshal: " + err.Error()
		return entry
	}

	// Уплотняем JSON, чтобы оценить его "чистый" размер без отступов
	var compact bytes.Buffer
	if err = jsonstd.Compact(&compact, jsonBytes); err != nil {
		entry.Err = "json.Compact failed"
		return entry
	}

	// Проверяем превышение лимита на размер
	if compact.Len() > maxLogSizeBytes {
		entry.Body = nil
		entry.TruncatedAt = compact.Len()
		return entry
	}

	// Демаршалим JSON в map[string]any для фильтрации
	var raw map[string]any
	if err := json.Unmarshal(jsonBytes, &raw); err != nil {
		entry.Err = "json unmarshal: " + err.Error()
		return entry
	}

	// Рекурсивно фильтруем base64, пустые строки и бесполезные вложенности
	entry.Body = deepFilter(raw)

	return entry
}

// deepFilter рекурсивно обходит JSON-структуру и удаляет:
//
//   - пустые строки или объекты;
//   - base64-строки (возможно бинарные данные);
//   - вложенные массивы/объекты, полностью состоящие из отфильтрованных значений.
func deepFilter(v any) any {
	switch val := v.(type) {
	case map[string]any:
		res := make(map[string]any)
		for k, v2 := range val {
			filtered := deepFilter(v2)
			if filtered != nil {
				res[k] = filtered
			}
		}
		if len(res) == 0 {
			return nil
		}
		return res

	case []any:
		res := make([]any, 0)
		for _, v2 := range val {
			filtered := deepFilter(v2)
			if filtered != nil {
				res = append(res, filtered)
			}
		}
		if len(res) == 0 {
			return nil
		}
		return res

	case string:
		// Убираем строки, похожие на base64 или пустые
		if isLikelyBase64(val) || val == "" {
			return nil
		}
		return val

	case []byte:
		// []byte — также фильтруем, если выглядит как base64 + ASCII
		s := string(val)
		if isLikelyBase64(s) && isPrintableASCII(s) {
			return nil
		}
		return s // можно вернуть []byte, если важна точность типа

	default:
		return v
	}
}

// isLikelyBase64 проверяет, может ли строка быть корректным base64.
// Используется как эвристика для фильтрации бинарных данных.
func isLikelyBase64(s string) bool {
	if len(s) < 10_000 {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(s)
	return err == nil
}

// isPrintableASCII проверяет, содержит ли строка только печатаемые ASCII-символы.
func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			return false
		}
	}
	return true
}
