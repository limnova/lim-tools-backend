package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Respond preserves the endpoint's JSON schema. Marshal before committing
// a success status so encoding errors can still produce a complete problem.
func Respond(c *gin.Context, status int, body any) {
	if status == http.StatusNoContent {
		c.Status(status)
		return
	}
	data, err := json.Marshal(body)
	if err != nil {
		internalError(err).Abort(c)
		return
	}
	c.Data(status, "application/json; charset=utf-8", data)
}
