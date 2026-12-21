package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
)

const maxBodyBytes = 16 << 10

type handler struct {
	service *projects.Service
}

func Register(api *gin.RouterGroup, service *projects.Service) {
	h := handler{service}
	read := []string{http.MethodGet, http.MethodHead}
	api.Match(read, "/projects/:id/shares", httpx.OnlyQuery(), h.shares)
	api.POST("/projects/:id/shares", httpx.OnlyQuery(), h.invite)
	api.PUT("/projects/:id/shares/:shareId", httpx.OnlyQuery(), h.editShare)
	api.DELETE("/projects/:id/shares/:shareId", httpx.OnlyQuery(), h.editShare)
	api.POST("/shares/preview", httpx.OnlyQuery(), h.preview)
	api.POST("/shares/accept", httpx.OnlyQuery(), h.accept)
	api.POST("/projects", httpx.OnlyQuery(), h.create)
	api.Match(read, "/projects", httpx.OnlyQuery("after", "limit"), h.list)
	api.Match(read, "/projects/:id", httpx.OnlyQuery(), h.get)
	api.PUT("/projects/:id", httpx.OnlyQuery(), h.rename)
	api.DELETE("/projects/:id", httpx.OnlyQuery("version"), h.delete)
}

type createProjectInput struct {
	Name string `json:"name" binding:"required,max=100"`
}

func (h handler) create(c *gin.Context) {
	var in createProjectInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	p, err := h.service.Create(c.Request.Context(), in.Name)
	writeResult(c, http.StatusCreated, p, err)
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
	page, err := h.service.List(c.Request.Context(), in.After, in.Limit)
	writeResult(c, http.StatusOK, page, err)
}

func projectID(c *gin.Context) (int64, bool) {
	var path struct {
		ID int64 `uri:"id" binding:"min=1"`
	}
	if err := c.ShouldBindUri(&path); err != nil {
		httpx.Invalid(c, "path.id", "项目 ID 须为正整数")
		return 0, false
	}
	return path.ID, true
}

func (h handler) get(c *gin.Context) {
	id, ok := projectID(c)
	if !ok {
		return
	}
	p, err := h.service.Get(c.Request.Context(), id)
	writeResult(c, http.StatusOK, p, err)
}

type renameProjectInput struct {
	Name    string `json:"name" binding:"required,max=100"`
	Version int64  `json:"version" binding:"min=1"`
}

func (h handler) rename(c *gin.Context) {
	id, ok := projectID(c)
	var in renameProjectInput
	if !ok || !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	p, err := h.service.Rename(c.Request.Context(), id, in.Version, in.Name)
	writeResult(c, http.StatusOK, p, err)
}

func (h handler) delete(c *gin.Context) {
	id, ok := projectID(c)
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
	err := h.service.Delete(c.Request.Context(), id, in.Version)
	writeResult(c, http.StatusNoContent, nil, err)
}

func writeResult(c *gin.Context, status int, body any, err error) {
	switch {
	case err == nil:
		httpx.Respond(c, status, body)
	case errors.Is(err, projects.ErrForbidden):
		httpx.Error(c, http.StatusForbidden, "当前账号没有此操作权限")
	case errors.Is(err, projects.ErrInvalidShare):
		httpx.Error(c, http.StatusUnprocessableEntity, "请填写 1 到 40 个字符的备注，并选择有效权限")
	case errors.Is(err, projects.ErrInvitation):
		httpx.Error(c, http.StatusGone, "邀请已失效、已领取或已被撤销")
	case errors.Is(err, projects.ErrAlreadyShared):
		conflict(c, "project-already-shared", "当前账号已加入该项目")
	case errors.Is(err, projects.ErrInvalidName):
		httpx.Error(c, http.StatusUnprocessableEntity, "项目名称去除首尾空白后须为 1 到 100 个字符，且不能包含空字符")
	case errors.Is(err, projects.ErrInvalidPage):
		httpx.Error(c, http.StatusUnprocessableEntity, "分页参数无效")
	case errors.Is(err, projects.ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "项目不存在")
	case errors.Is(err, projects.ErrNameTaken):
		conflict(c, "project-name-taken", "项目名称已被使用")
	case errors.Is(err, projects.ErrConflict):
		conflict(c, "project-version-conflict", "项目已被修改，请重新获取后再操作")
	default:
		httpx.Failure(c, err)
	}
}

func conflict(c *gin.Context, kind, detail string) {
	httpx.Problem{
		Type:   "urn:react-demo:" + kind,
		Status: http.StatusConflict,
		Detail: detail,
	}.Abort(c)
}
