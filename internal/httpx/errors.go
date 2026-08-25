// Package httpx 提供 HTTP 层的统一错误、响应、路由与中间件工具。
package httpx

import (
	"errors"
	"net/http"
)

// APIError 为统一错误结构，code 供调用方程序化判断。
type APIError struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
	Status  int         `json:"-"`
}

// Error 实现 error 接口。
func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// NewError 构造 API 错误。
func NewError(status int, code, message string) *APIError {
	return &APIError{Code: code, Message: message, Status: status}
}

// WithDetails 附加错误明细。
func (e *APIError) WithDetails(d interface{}) *APIError {
	e.Details = d
	return e
}

// 常用错误构造。
func BadRequest(msg string) *APIError { return NewError(http.StatusBadRequest, "VALIDATION", msg) }
func NotFound(msg string) *APIError   { return NewError(http.StatusNotFound, "NOT_FOUND", msg) }
func Conflict(msg string) *APIError   { return NewError(http.StatusConflict, "CONFLICT", msg) }
func Internal(msg string) *APIError   { return NewError(http.StatusInternalServerError, "INTERNAL", msg) }

// MapError 将领域错误映射为 HTTP 错误；无法识别时按 500 处理。
func MapError(err error) *APIError {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	return Internal("服务内部错误")
}
