package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// OnlyQuery rejects misspelled parameters instead of silently ignoring them.
func OnlyQuery(allowed ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		query, err := url.ParseQuery(c.Request.URL.RawQuery)
		if err != nil {
			Invalid(c, "query", "invalid query string")
			return
		}
		for key := range query {
			if !slices.Contains(allowed, key) {
				Invalid(c, "query."+key, "unknown query parameter")
				return
			}
		}
	}
}

// BindJSON accepts a single, bounded JSON object. Keep strict decoding local
// to this request so other Gin handlers can choose their own input policy.
func BindJSON(c *gin.Context, dst any, limit int64) bool {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		var network net.Error
		switch {
		case errors.As(err, &tooLarge):
			Error(c, http.StatusRequestEntityTooLarge, "请求体超过大小限制")
		case errors.As(err, &network) && network.Timeout():
			Error(c, http.StatusRequestTimeout, "读取请求体超时")
		default:
			Problem{Status: http.StatusInternalServerError, Detail: "无法读取请求体", Cause: err}.Abort(c)
		}
		return false
	}
	if len(body) == 0 {
		Error(c, http.StatusBadRequest, "request body is required")
		return false
	}
	if header := c.GetHeader("Content-Type"); header != "" {
		mediaType, _, err := mime.ParseMediaType(header)
		if err != nil || (mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
			Error(c, http.StatusUnsupportedMediaType, "请求体须为 JSON")
			return false
		}
	}
	// Decode alone accepts a second value or trailing garbage.
	if !json.Valid(body) {
		Error(c, http.StatusBadRequest, "JSON 格式无效")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		Invalid(c, "body", "请求体包含未知字段或字段类型错误")
		return false
	}
	if err := binding.Validator.ValidateStruct(dst); err != nil {
		Invalid(c, "body", "缺少必填字段或字段值超出范围")
		return false
	}
	return true
}
