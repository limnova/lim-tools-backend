package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	projectapi "github.com/limnova/lim-tools-backend/internal/modules/projects/httpapi"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

func NewHandler(repo projects.Repository, ping func(context.Context) error, log *slog.Logger, verify identity.Verify) http.Handler {
	return httpx.Middleware(log, newRouter(repo, ping, verify))
}

func newRouter(repo projects.Repository, ping func(context.Context) error, verify identity.Verify) *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.HandleMethodNotAllowed = true
	_ = router.SetTrustedProxies(nil)
	router.Use(func(c *gin.Context) {
		// Keep the outer request log on route templates, never raw URLs.
		c.Request.Pattern = c.FullPath()
	})
	router.NoRoute(func(c *gin.Context) {
		httpx.Error(c, http.StatusNotFound, "接口不存在")
	})
	router.NoMethod(func(c *gin.Context) {
		httpx.Error(c, http.StatusMethodNotAllowed, "该接口不支持此请求方法")
	})
	registerHealth(router, ping)
	registerDocs(router)
	api := router.Group("/api/v1", authenticate(verify))
	api.Match([]string{http.MethodGet, http.MethodHead}, "/me", httpx.OnlyQuery(), currentUser)
	projectapi.Register(api, projects.NewService(repo))
	return router
}

func registerHealth(router *gin.Engine, ping func(context.Context) error) {
	read := []string{http.MethodGet, http.MethodHead}
	healthy := func(c *gin.Context) {
		httpx.Respond(c, http.StatusOK, gin.H{"status": "ok"})
	}
	router.Match(read, "/healthz", httpx.OnlyQuery(), healthy)
	router.Match(read, "/readyz", httpx.OnlyQuery(), func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			httpx.Problem{Status: http.StatusServiceUnavailable, Detail: "数据库暂不可用", Cause: err}.Abort(c)
			return
		}
		healthy(c)
	})
}
