package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

const maxBodyBytes = 16 << 10

type handler struct {
	service *projects.Service
}

func Register(api *gin.RouterGroup, service *projects.Service) {
	h := handler{service: service}
	readMethods := []string{http.MethodGet, http.MethodHead}

	api.POST("/projects", httpx.OnlyQuery(), h.create)
	api.Match(readMethods, "/projects", httpx.OnlyQuery("after", "limit"), h.list)
	api.Match(readMethods, "/projects/:id", httpx.OnlyQuery(), h.get)
	api.PUT("/projects/:id", httpx.OnlyQuery(), h.rename)
	api.DELETE("/projects/:id", httpx.OnlyQuery("version"), h.delete)

	api.Match(readMethods, "/projects/:id/shares", httpx.OnlyQuery(), h.listShares)
	api.POST("/projects/:id/shares", httpx.OnlyQuery(), h.invite)
	api.PUT("/projects/:id/shares/:shareId", httpx.OnlyQuery(), h.changeShareRole)
	api.DELETE("/projects/:id/shares/:shareId", httpx.OnlyQuery(), h.revokeShare)
	api.POST("/shares/preview", httpx.OnlyQuery(), h.previewInvitation)
	api.POST("/shares/accept", httpx.OnlyQuery(), h.acceptInvitation)
}

func currentActor(c *gin.Context) identity.Actor {
	return identity.From(c.Request.Context())
}

func bindProjectID(c *gin.Context) (int64, bool) {
	var path struct {
		ID int64 `uri:"id" binding:"min=1"`
	}
	if err := c.ShouldBindUri(&path); err != nil {
		httpx.Invalid(c, "path.id", "项目 ID 须为正整数")
		return 0, false
	}
	return path.ID, true
}

type createProjectInput struct {
	Name string `json:"name"`
}

func (h handler) create(c *gin.Context) {
	var in createProjectInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	project, err := h.service.Create(c.Request.Context(), currentActor(c), in.Name)
	writeResult(c, http.StatusCreated, project, err)
}

type listProjectsInput struct {
	After int64 `form:"after" binding:"min=0"`
	Limit int   `form:"limit,default=20" binding:"min=1,max=100"`
}

func (h handler) list(c *gin.Context) {
	var in listProjectsInput
	if err := c.ShouldBindQuery(&in); err != nil {
		httpx.Invalid(c, "query", "after 须为非负整数，limit 须为 1 到 100 的整数")
		return
	}
	page, err := h.service.List(c.Request.Context(), currentActor(c), in.After, in.Limit)
	writeResult(c, http.StatusOK, page, err)
}

func (h handler) get(c *gin.Context) {
	id, ok := bindProjectID(c)
	if !ok {
		return
	}
	project, err := h.service.Get(c.Request.Context(), currentActor(c), id)
	writeResult(c, http.StatusOK, project, err)
}

type renameProjectInput struct {
	Name    string `json:"name"`
	Version int64  `json:"version" binding:"min=1"`
}

func (h handler) rename(c *gin.Context) {
	id, ok := bindProjectID(c)
	var in renameProjectInput
	if !ok || !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	project, err := h.service.Rename(c.Request.Context(), currentActor(c), id, in.Version, in.Name)
	writeResult(c, http.StatusOK, project, err)
}

func (h handler) delete(c *gin.Context) {
	id, ok := bindProjectID(c)
	if !ok {
		return
	}
	var in struct {
		Version int64 `form:"version" binding:"min=1"`
	}
	if err := c.ShouldBindQuery(&in); err != nil {
		httpx.Invalid(c, "query.version", "须提供上次查询得到的正整数版本号")
		return
	}
	err := h.service.Delete(c.Request.Context(), currentActor(c), id, in.Version)
	writeResult(c, http.StatusNoContent, nil, err)
}
