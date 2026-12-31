package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
)

const (
	problemNamespace = "urn:react-demo:"

	problemProjectNotFound   = problemNamespace + "project-not-found"
	problemNameTaken         = problemNamespace + "project-name-taken"
	problemVersionConflict   = problemNamespace + "project-version-conflict"
	problemAlreadyShared     = problemNamespace + "project-already-shared"
	problemInvalidName       = problemNamespace + "project-name-invalid"
	problemInvalidPage       = problemNamespace + "project-page-invalid"
	problemInvalidShareLabel = problemNamespace + "share-label-invalid"
	problemInvalidShareRole  = problemNamespace + "share-role-invalid"
	problemInvitationGone    = problemNamespace + "invitation-unavailable"
)

func writeResult(c *gin.Context, status int, body any, err error) {
	if err == nil {
		httpx.Respond(c, status, body)
		return
	}
	if problem, ok := mapDomainError(err); ok {
		problem.Abort(c)
		return
	}
	httpx.Failure(c, err)
}

func mapDomainError(err error) (httpx.Problem, bool) {
	switch {
	case errors.Is(err, projects.ErrForbidden):
		return httpx.Problem{
			Status: http.StatusForbidden,
			Detail: "当前账号没有此操作权限",
		}, true
	case errors.Is(err, projects.ErrNotFound):
		return httpx.Problem{
			Type:   problemProjectNotFound,
			Status: http.StatusNotFound,
			Detail: "项目不存在",
		}, true
	case errors.Is(err, projects.ErrNameTaken):
		return httpx.Problem{
			Type:   problemNameTaken,
			Status: http.StatusConflict,
			Detail: "项目名称已被使用",
		}, true
	case errors.Is(err, projects.ErrConflict):
		return httpx.Problem{
			Type:   problemVersionConflict,
			Status: http.StatusConflict,
			Detail: "项目已被修改，请重新获取后再操作",
		}, true
	case errors.Is(err, projects.ErrAlreadyShared):
		return httpx.Problem{
			Type:   problemAlreadyShared,
			Status: http.StatusConflict,
			Detail: "当前账号已加入该项目",
		}, true
	case errors.Is(err, projects.ErrInvitation):
		return httpx.Problem{
			Type:   problemInvitationGone,
			Status: http.StatusGone,
			Detail: "邀请已失效、已领取或已被撤销",
		}, true
	case errors.Is(err, projects.ErrInvalidName):
		return httpx.Problem{
			Type:   problemInvalidName,
			Status: http.StatusUnprocessableEntity,
			Detail: "项目名称去除首尾空白后须为 1 到 100 个字符，且不能包含空字符",
		}, true
	case errors.Is(err, projects.ErrInvalidPage):
		return httpx.Problem{
			Type:   problemInvalidPage,
			Status: http.StatusUnprocessableEntity,
			Detail: "分页参数无效",
		}, true
	case errors.Is(err, projects.ErrInvalidShareLabel):
		return httpx.Problem{
			Type:   problemInvalidShareLabel,
			Status: http.StatusUnprocessableEntity,
			Detail: "请填写 1 到 40 个字符的备注，且不能包含空字符",
		}, true
	case errors.Is(err, projects.ErrInvalidShareRole):
		return httpx.Problem{
			Type:   problemInvalidShareRole,
			Status: http.StatusUnprocessableEntity,
			Detail: "请选择有效的共享权限",
		}, true
	default:
		return httpx.Problem{}, false
	}
}
