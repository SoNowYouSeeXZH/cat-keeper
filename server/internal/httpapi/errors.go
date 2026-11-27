package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"cat-keeper/server/internal/apperr"
	"cat-keeper/server/internal/datex"
)

// errorBody 是所有错误响应的统一格式：前端按 code 判断，把 message 直接展示给用户。
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// internalError 是未知错误时返回给前端的内容。故意不带细节，SQL、文件路径等内部信息只写日志。
var internalError = errorBody{Code: "INTERNAL", Message: "服务器开小差了，请稍后再试"}

// writeError 把任意错误写成统一的 JSON 响应，并中止后续处理。
func writeError(c *gin.Context, log *slog.Logger, err error) {
	if ae, ok := apperr.As(err); ok {
		c.AbortWithStatusJSON(ae.Status, errorBody{Code: ae.Code, Message: ae.Message})
		return
	}
	log.Error("未处理的错误", "err", err, "request_id", requestID(c), "route", c.FullPath())
	c.AbortWithStatusJSON(500, internalError)
}

// handlerFunc 是本项目 handler 的签名：比 gin.HandlerFunc 多一个 error 返回值。
// handler 里遇到错误直接 return err，不用每次都手写错误响应。
type handlerFunc func(c *gin.Context) error

// wrap 把 handlerFunc 转成 Gin 认识的 gin.HandlerFunc，出错时统一交给 writeError。
func wrap(log *slog.Logger, fn handlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := fn(c); err != nil {
			writeError(c, log, err)
		}
	}
}

// bindJSON 把请求体解析到 dst；格式不对时返回 400。
// 这里只管「JSON 能不能解析」，字段是否合法由 service 层校验。
func bindJSON(c *gin.Context, dst any) error {
	if err := c.ShouldBindJSON(dst); err != nil {
		// 日期字段格式不对时给出具体提示，其他格式问题统一提示
		if errors.Is(err, datex.ErrFormat) {
			return apperr.Invalid(datex.ErrFormat.Error())
		}
		return apperr.BadRequest("INVALID_JSON", "请求格式不正确")
	}
	return nil
}

// bindOptionalJSON 和 bindJSON 一样，但允许不传请求体（这时 dst 保持零值）。
func bindOptionalJSON(c *gin.Context, dst any) error {
	body, err := c.GetRawData()
	if err != nil {
		return apperr.BadRequest("INVALID_JSON", "请求格式不正确")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, dst); err != nil {
		if errors.Is(err, datex.ErrFormat) {
			return apperr.Invalid(datex.ErrFormat.Error())
		}
		return apperr.BadRequest("INVALID_JSON", "请求格式不正确")
	}
	return nil
}

// pathID 读取路径参数里的数字 id，比如 /pets/:id。
// 不是正整数时按「不存在」处理，和查不到的情况返回一样的结果。
func pathID(c *gin.Context, name string) (uint64, error) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		return 0, apperr.NotFound("NOT_FOUND", "内容不存在")
	}
	return id, nil
}
