package errcode

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Что покрыто:
//	- New создаёт ошибку с правильными значениями.
//	- Wrapped() корректно сообщает статус.
//	- Error() возвращает правильную строку.
//	- Unwrap() извлекает ErrModuleCode, если возможно.
//	- Unwrap() возвращает нулевую структуру, если тип не совпадает.

func TestNewError(t *testing.T) {
	err := New("auth", "token expired", 401)

	// Проверка соответствия типу
	var emc ErrModuleCode
	ok := errors.As(err, &emc)
	assert.True(t, ok, "должен быть типа ErrModuleCode")

	// Проверка полей
	assert.Equal(t, "auth", emc.Module)
	assert.Equal(t, "token expired", emc.Message)
	assert.Equal(t, 401, emc.Code)
	assert.True(t, emc.Wrapped(), "wrapped должен быть true")

	// Проверка строки ошибки
	expectedError := "401 auth token expired"
	assert.Equal(t, expectedError, err.Error())
}

func TestUnwrap_Valid(t *testing.T) {
	err := New("db", "connection failed", 500)

	unwrapped := Unwrap(err)
	assert.Equal(t, "db", unwrapped.Module)
	assert.Equal(t, "connection failed", unwrapped.Message)
	assert.Equal(t, 500, unwrapped.Code)
	assert.True(t, unwrapped.Wrapped())
}

func TestUnwrap_Invalid(t *testing.T) {
	// err не содержит ErrModuleCode
	err := errors.New("some generic error")

	unwrapped := Unwrap(err)
	assert.Equal(t, "", unwrapped.Module)
	assert.Equal(t, "", unwrapped.Message)
	assert.Equal(t, 0, unwrapped.Code)
	assert.False(t, unwrapped.Wrapped())
}

// TestNewError_EmptyFields Пустые строки и код 0
func TestNewError_EmptyFields(t *testing.T) {
	err := New("", "", 0)

	var emc ErrModuleCode
	ok := errors.As(err, &emc)
	assert.True(t, ok, "должен быть типа ErrModuleCode")
	assert.Equal(t, "", emc.Module)
	assert.Equal(t, "", emc.Message)
	assert.Equal(t, 0, emc.Code)
	assert.True(t, emc.Wrapped())

	assert.Equal(t, "0  ", err.Error(), "формат строки ошибки с пустыми значениями")
}

// TestNewError_LongStrings	Очень длинные строки модуля и сообщения
func TestNewError_LongStrings(t *testing.T) {
	longModule := string(make([]byte, 1000))
	longMsg := string(make([]byte, 2000))

	err := New(longModule, longMsg, 999)
	emc := Unwrap(err)

	assert.Equal(t, 999, emc.Code)
	assert.Equal(t, 1000, len(emc.Module))
	assert.Equal(t, 2000, len(emc.Message))
	assert.True(t, emc.Wrapped())
}

// TestUnwrap_NonMatchingErrorType	Невалидный тип ошибки
func TestUnwrap_NonMatchingErrorType(t *testing.T) {
	// Ошибка не ErrModuleCode
	err := fmt.Errorf("wrapped: %w", errors.New("base error"))

	unwrapped := Unwrap(err)
	assert.Equal(t, "", unwrapped.Module)
	assert.Equal(t, "", unwrapped.Message)
	assert.Equal(t, 0, unwrapped.Code)
	assert.False(t, unwrapped.Wrapped())
}

// TestNewUnwrapPreservesData	Связность New → Unwrap → Error
func TestNewUnwrapPreservesData(t *testing.T) {
	orig := New("core", "internal panic", 500)
	unwrapped := Unwrap(orig)

	assert.Equal(t, "core", unwrapped.Module)
	assert.Equal(t, "internal panic", unwrapped.Message)
	assert.Equal(t, 500, unwrapped.Code)

	// Проверяем, что текст ошибки содержит все элементы
	assert.Contains(t, orig.Error(), "500")
	assert.Contains(t, orig.Error(), "core")
	assert.Contains(t, orig.Error(), "internal panic")
}
