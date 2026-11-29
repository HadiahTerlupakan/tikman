package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/middleware"
	"github.com/tikman/olt-provisioning/internal/services"
)

// AddWAN adds a WAN connection to the device in :id.
func (h *ACSHandler) AddWAN(c *gin.Context) {
	h.wanSpec(c, h.svc.AddWAN)
}

// UpdateWAN changes the WAN connection the body's path names.
func (h *ACSHandler) UpdateWAN(c *gin.Context) {
	h.wanSpec(c, h.svc.UpdateWAN)
}

// DeleteWAN deletes the WAN connection in ?path=.
func (h *ACSHandler) DeleteWAN(c *gin.Context) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	actor, _ := middleware.GetUserID(c)
	h.respondSet(c)(h.svc.DeleteWAN(c.Request.Context(), id, c.Query("path"), actor))
}

func (h *ACSHandler) wanSpec(c *gin.Context, run func(context.Context, uuid.UUID, services.ACSWanSpec, uuid.UUID) (*services.ACSActionResult, error)) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	var spec services.ACSWanSpec
	if c.ShouldBindJSON(&spec) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Permintaan tidak valid"})
		return
	}
	actor, _ := middleware.GetUserID(c)
	h.respondSet(c)(run(c.Request.Context(), id, spec, actor))
}
