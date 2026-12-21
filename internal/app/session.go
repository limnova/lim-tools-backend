package app

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

func authenticate(verify identity.Verify) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		reject := func() {
			c.Header("WWW-Authenticate", "Bearer")
			httpx.Error(c, http.StatusUnauthorized, "请先登录或重新登录")
		}
		values := c.Request.Header.Values("Authorization")
		if len(values) != 1 || len(values[0]) > 16384 || verify == nil {
			reject()
			return
		}
		scheme, token, ok := strings.Cut(values[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t,") {
			reject()
			return
		}
		ctx := c.Request.Context()
		actor, err := verify(ctx, token)
		if err != nil || actor.UserID == "" {
			reject()
			return
		}
		c.Request = c.Request.WithContext(identity.WithActor(ctx, actor))
	}
}

func currentUser(c *gin.Context) {
	httpx.Respond(c, http.StatusOK, identity.From(c.Request.Context()))
}
