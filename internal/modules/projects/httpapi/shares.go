package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
)

func bindSharePath(c *gin.Context) (projectID, shareID int64, ok bool) {
	var path struct {
		ID      int64 `uri:"id" binding:"min=1"`
		ShareID int64 `uri:"shareId" binding:"min=1"`
	}
	if err := c.ShouldBindUri(&path); err != nil {
		httpx.Invalid(c, "path", "项目和邀请 ID 须为正整数")
		return 0, 0, false
	}
	return path.ID, path.ShareID, true
}

func (h handler) listShares(c *gin.Context) {
	id, ok := bindProjectID(c)
	if !ok {
		return
	}
	items, err := h.service.ListShares(c.Request.Context(), currentActor(c), id)
	writeResult(c, http.StatusOK, gin.H{"items": items}, err)
}

func (h handler) invite(c *gin.Context) {
	id, ok := bindProjectID(c)
	var in struct {
		Label string             `json:"label"`
		Role  projects.ShareRole `json:"role"`
	}
	if !ok || !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	invitation, err := h.service.Invite(c.Request.Context(), currentActor(c), id, in.Label, in.Role)
	writeResult(c, http.StatusCreated, invitation, err)
}

func (h handler) changeShareRole(c *gin.Context) {
	projectID, shareID, ok := bindSharePath(c)
	var in struct {
		Role projects.ShareRole `json:"role"`
	}
	if !ok || !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	share, err := h.service.ChangeShareRole(c.Request.Context(), currentActor(c), projectID, shareID, in.Role)
	writeResult(c, http.StatusOK, share, err)
}

func (h handler) revokeShare(c *gin.Context) {
	projectID, shareID, ok := bindSharePath(c)
	if !ok {
		return
	}
	err := h.service.RevokeShare(c.Request.Context(), currentActor(c), projectID, shareID)
	writeResult(c, http.StatusNoContent, nil, err)
}

type invitationInput struct {
	Token string `json:"token" binding:"required,max=128"`
}

func (h handler) previewInvitation(c *gin.Context) {
	var in invitationInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	result, err := h.service.PreviewInvitation(c.Request.Context(), currentActor(c), in.Token)
	writeResult(c, http.StatusOK, result, err)
}

func (h handler) acceptInvitation(c *gin.Context) {
	var in invitationInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	projectID, err := h.service.AcceptInvitation(c.Request.Context(), currentActor(c), in.Token)
	writeResult(c, http.StatusOK, gin.H{"projectId": projectID}, err)
}
