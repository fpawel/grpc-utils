package errcode

import (
	"errors"
	"fmt"
)

// ErrModuleCode представляет собой структуру ошибки с дополнительной информацией о модуле, сообщении и коде ошибки.
// Поле wrapped используется для указания, обёрнута ли ошибка (для удобства различения "новых" и "распакованных" ошибок).
type ErrModuleCode struct {
	Module  string // Название модуля, в котором произошла ошибка
	Message string // Описание ошибки
	Code    int    // Уникальный числовой код ошибки
	wrapped bool   // Флаг, указывающий, была ли ошибка создана через New (true) или извлечена через Unwrap (false)
}

// Unwrap извлекает ошибку типа ErrModuleCode из обёрнутой ошибки.
// Если err не является ErrModuleCode, возвращается нулевая структура ErrModuleCode.
// Используется errors.As для безопасного приведения типа.
func Unwrap(err error) ErrModuleCode {
	var e ErrModuleCode
	_ = errors.As(err, &e) // Пытаемся привести err к ErrModuleCode; игнорируем результат, так как возвращаем e в любом случае
	return e
}

// New создает новую ошибку типа ErrModuleCode с заданным модулем, сообщением и кодом.
// Возвращаемое значение реализует интерфейс error.
func New(module, message string, code int) error {
	return ErrModuleCode{
		Module:  module,
		Message: message,
		Code:    code,
		wrapped: true, // Устанавливаем флаг wrapped в true, т.к. ошибка создана явно
	}
}

// Wrapped возвращает значение поля wrapped — индикатор того, создавалась ли ошибка функцией New.
func (x ErrModuleCode) Wrapped() bool {
	return x.wrapped
}

// Error реализует интерфейс error для структуры ErrModuleCode.
// Формат возвращаемой строки: "<код> <модуль> <сообщение>"
func (x ErrModuleCode) Error() string {
	return fmt.Sprintf("%d %s %s", x.Code, x.Module, x.Message)
}
