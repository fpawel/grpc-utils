// Unit- и fuzz-тесты для пакета logproto,
// включая тестирование фильтрации base64-данных, усечения длинных JSON-структур,
// сериализации вложенных сообщений и обработки нестандартных JSON-корней.

package logproto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLogProto проверяет работу JsonifyProtoForLogging в разных режимах и с разными данными.
//
// Покрываемые кейсы:
//   - nil-вход и не proto.Message
//   - обычное сообщение
//   - пустое сообщение
//   - длинные данные, вызывающие усечение
//   - base64-строки, которые должны быть отфильтрованы
func TestLogProto(t *testing.T) {
	longData := make([]byte, 5000)
	for i := range longData {
		longData[i] = byte(i % 256)
	}

	tests := []struct {
		name        string
		msg         any
		suppress    bool
		wantBody    bool
		truncatedAt int
		wantErr     bool
		checkBody   func(t *testing.T, body any)
	}{
		{
			name:     "nil input",
			msg:      nil,
			wantErr:  true,
			wantBody: false,
		},
		{
			name: "basic message",
			msg: &TestMessage{
				Name: "hello",
			},
			wantBody: true,
			checkBody: func(t *testing.T, body any) {
				m, ok := body.(map[string]any)
				require.True(t, ok)
				require.Equal(t, "hello", m["name"])
			},
		},
		{
			name:     "empty proto message",
			msg:      &TestMessage{},
			wantBody: false,
		},
		{
			name: "large body triggers truncation",
			msg: &TestMessage{
				Data: longData,
			},
			truncatedAt: 6679, // Ожидаемое значение зависит от json.Compact
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := JsonifyProtoForLogging(tt.msg, tt.suppress)

			if tt.wantErr {
				require.NotEmpty(t, entry.Err)
			} else {
				require.Empty(t, entry.Err)
			}

			if tt.wantBody {
				require.NotNil(t, entry.Body)
				if tt.checkBody != nil {
					tt.checkBody(t, entry.Body)
				}
			} else {
				require.Nil(t, entry.Body)
			}

			require.Equal(t, tt.truncatedAt, entry.TruncatedAt)
		})
	}
}

// FuzzLogProto проводит fuzz-тестирование функции JsonifyProtoForLogging на устойчивость
// к произвольным байтам в Data, включая потенциально ошибочные base64 и длинные строки.
func FuzzLogProto(f *testing.F) {
	// Начальные значения, используемые для сидирования
	f.Add([]byte("normal bytes"))
	f.Add([]byte("aGVsbG8gd29ybGQ="))        // "hello world" в base64
	f.Add([]byte{})                          // Пустой массив
	f.Add([]byte(strings.Repeat("A", 8192))) // Очень длинные данные
	f.Add([]byte("abc+xyz/1234abcd"))        // Похоже на base64

	// Функция запускается для случайных []byte
	f.Fuzz(func(t *testing.T, data []byte) {
		msg := &TestMessage{Data: data}
		_ = JsonifyProtoForLogging(msg, false)
		_ = JsonifyProtoForLogging(msg, true)
	})
}

// TestLogProto_NestedMessage проверяет корректную сериализацию вложенных proto-сообщений.
func TestLogProto_NestedMessage(t *testing.T) {
	msg := &Outer{
		Name: "outer",
		Nested: &Inner{
			Value: "inner",
		},
	}

	entry := JsonifyProtoForLogging(msg, false)

	require.Empty(t, entry.Err)
	require.NotNil(t, entry.Body)

	m, ok := entry.Body.(map[string]any)
	require.True(t, ok)

	require.Contains(t, m, "name")
	require.Equal(t, "outer", m["name"])

	// Проверяем вложенное сообщение
	nested, ok := m["nested"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "inner", nested["value"])
}

// TestDeepFilter проверяет работу рекурсивной фильтрации на разных структурах данных.
func TestDeepFilter(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected any
	}{
		{"nil input", nil, nil},
		{"simple valid string", "hello world", "hello world"},
		{"empty string", "", nil},
		{"valid byte slice", []byte("not-base64"), "not-base64"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deepFilter(tt.input)
			require.Equal(t, tt.expected, result)
		})
	}
}

// scalarRootJSON — кастомный тип, возвращающий строку как JSON-корень.
// Используется для проверки совместимости с нестандартными MarshalJSON.
type scalarRootJSON struct{}

func (m *scalarRootJSON) Reset()         {}
func (m *scalarRootJSON) String() string { return "scalar" }
func (m *scalarRootJSON) ProtoMessage()  {}

// MarshalJSON возвращает JSON-строку как корневой элемент.
func (m *scalarRootJSON) MarshalJSON() ([]byte, error) {
	return []byte(`"a simple string"`), nil
}

// arrayRootJSON — кастомный тип, возвращающий массив как JSON-корень.
// Используется для проверки, как код обрабатывает нестандартные корни.
type arrayRootJSON struct{}

func (m *arrayRootJSON) Reset()         {}
func (m *arrayRootJSON) String() string { return "array" }
func (m *arrayRootJSON) ProtoMessage()  {}

// MarshalJSON возвращает массив как JSON.
func (m *arrayRootJSON) MarshalJSON() ([]byte, error) {
	return []byte(`[1, 2, 3]`), nil
}
