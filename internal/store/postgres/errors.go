package postgres

import (
	"errors"
	"fmt"
)

// ValidationError 表示调用参数不合法（可安全展示给用户）；其余错误视为内部故障。
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

// Validationf 构造一条面向用户的参数校验错误。
func Validationf(format string, args ...any) error {
	return &ValidationError{msg: fmt.Sprintf(format, args...)}
}

// IsValidation 判断 err 是否为参数校验错误。
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}
