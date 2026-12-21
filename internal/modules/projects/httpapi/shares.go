package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
)

func (h handler) invite(c *gin.Context) {
	id, ok := projectID(c)
	var in struct {
		Label string `json:"label" binding:"required,max=40"`
		Role  string `json:"role" binding:"omitempty,oneof=viewer editor"`
	}
	if !ok || !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	invite, err := h.service.Invite(c.Request.Context(), id, in.Label, in.Role)
	writeResult(c, http.StatusCreated, invite, err)
}

func (h handler) shares(c *gin.Context) {
	id, ok := projectID(c)
	if !ok {
		return
	}
	items, err := h.service.Shares(c.Request.Context(), id)
	writeResult(c, http.StatusOK, gin.H{"items": items}, err)
}

func (h handler) editShare(c *gin.Context) {
	var path struct {
		ID      int64 `uri:"id" binding:"min=1"`
		ShareID int64 `uri:"shareId" binding:"min=1"`
	}
	if err := c.ShouldBindUri(&path); err != nil {
		httpx.Invalid(c, "path", "项目和邀请 ID 须为正整数")
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodDelete {
		writeResult(c, http.StatusNoContent, nil, h.service.Revoke(ctx, path.ID, path.ShareID))
		return
	}
	var in struct {
		Role string `json:"role" binding:"required,oneof=viewer editor"`
	}
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	share, err := h.service.ChangeRole(ctx, path.ID, path.ShareID, in.Role)
	writeResult(c, http.StatusOK, share, err)
}

type invitationInput struct {
	Token string `json:"token" binding:"required,max=128"`
}

func (h handler) preview(c *gin.Context) {
	var in invitationInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	result, err := h.service.Preview(c.Request.Context(), in.Token)
	writeResult(c, http.StatusOK, result, err)
}

func (h handler) accept(c *gin.Context) {
	var in invitationInput
	if !httpx.BindJSON(c, &in, maxBodyBytes) {
		return
	}
	projectID, err := h.service.Accept(c.Request.Context(), in.Token)
	writeResult(c, http.StatusOK, gin.H{"projectId": projectID}, err)
}
