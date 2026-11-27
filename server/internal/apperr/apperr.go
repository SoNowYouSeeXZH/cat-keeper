// Package apperr 定义业务错误。
//
// 每个业务错误带三样东西：给前端判断用的错误码（如 PET_NOT_FOUND）、给用户看的中文提示、
// 对应的 HTTP 状态码。service 层只管返回这种错误，HTTP 层负责把它写成响应。
package apperr

import (
	"errors"
	"net/http"
)

// Error 是业务错误。实现了 error 接口（有 Error() string 方法），可以像普通 error 一样返回和包装。
type Error struct {
	Status  int    // HTTP 状态码
	Code    string // 机器可读的错误码
	Message string // 给用户看的提示
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// New 创建业务错误。一般用下面几个更具体的构造函数。
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// BadRequest 表示参数有问题（400）。
func BadRequest(code, message string) *Error { return New(http.StatusBadRequest, code, message) }

// Invalid 是最常用的参数校验错误，错误码固定为 INVALID_ARGUMENT。
func Invalid(message string) *Error { return BadRequest("INVALID_ARGUMENT", message) }

// Unauthorized 表示不知道你是谁（401）。
func Unauthorized(code, message string) *Error { return New(http.StatusUnauthorized, code, message) }

// Forbidden 表示知道你是谁，但你没有权限（403）。
func Forbidden(code, message string) *Error { return New(http.StatusForbidden, code, message) }

// NotFound 表示不存在，或者不属于你的家庭（404）。两种情况故意不区分，避免泄露别人的数据是否存在。
func NotFound(code, message string) *Error { return New(http.StatusNotFound, code, message) }

// Conflict 表示当前状态不允许这个操作（409），比如邀请已经被用过。
func Conflict(code, message string) *Error { return New(http.StatusConflict, code, message) }

// NotImplemented 表示服务器没有开启这个功能（501），比如没配置微信登录时调 /login。
func NotImplemented(code, message string) *Error {
	return New(http.StatusNotImplemented, code, message)
}

// As 从错误链里取出 *Error。
// 错误可能被 fmt.Errorf("...: %w", err) 包装过好几层，errors.As 会一层层往里找。
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
