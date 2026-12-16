package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Problem contains public error details. Cause is classified for the access
// log only. Its message may contain credentials or user input.
type Problem struct {
	Type      string        `json:"type,omitempty"`
	Title     string        `json:"title"`
	Status    int           `json:"status"`
	Detail    string        `json:"detail"`
	RequestID string        `json:"requestId"`
	Errors    []ErrorDetail `json:"errors,omitempty"`
	Cause     error         `json:"-"`
}

type ErrorDetail struct {
	Location string `json:"location"`
	Message  string `json:"message"`
}

func (p Problem) Abort(c *gin.Context) {
	c.Abort()
	if !c.Writer.Written() {
		p.write(c.Writer, c.Request)
	}
}

func (p Problem) write(w http.ResponseWriter, r *http.Request) {
	if info, ok := r.Context().Value(failureKey{}).(*failure); ok {
		info.problemType, info.cause = p.Type, p.Cause
	}
	p.RequestID = w.Header().Get(requestIDHeader)
	p.Title = http.StatusText(p.Status)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func Error(c *gin.Context, status int, detail string) {
	Problem{Status: status, Detail: detail}.Abort(c)
}

func Invalid(c *gin.Context, location, message string) {
	Problem{
		Status: http.StatusUnprocessableEntity,
		Detail: "validation failed",
		Errors: []ErrorDetail{{Location: location, Message: message}},
	}.Abort(c)
}

// Failure handles errors not mapped to a public problem by the module.
func Failure(c *gin.Context, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		Problem{Status: http.StatusGatewayTimeout, Detail: "请求超时", Cause: err}.Abort(c)
		return
	}
	internalError(err).Abort(c)
}

func internalError(err error) Problem {
	return Problem{Status: http.StatusInternalServerError, Detail: "服务内部错误", Cause: err}
}
