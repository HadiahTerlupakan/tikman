package api

import (
	"github.com/gin-gonic/gin"
	"github.com/tikman/olt-provisioning/internal/middleware"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/services"
)

// registerACSRoutes covers the CPEs acsd manages. Reading and summoning are
// open to every role; refresh, reboot and changing WiFi or WAN touch the
// customer's line, so they are for admins and technicians.
func (h *handlers) registerACSRoutes(api *gin.RouterGroup, authenticated gin.HandlerFunc) {
	operator := middleware.RequireRole(models.UserRoleAdmin, models.UserRoleTechnician)

	devices := api.Group("/acs/devices")
	devices.Use(authenticated)
	{
		devices.GET("", h.acsHandler.List)
		devices.GET("/:id", h.acsHandler.Get)
		devices.GET("/:id/parameters", h.acsHandler.Parameters)
		devices.POST("/:id/summon", h.acsHandler.Act(services.ACSActionSummon))
		devices.POST("/:id/refresh", operator, h.acsHandler.Act(services.ACSActionRefresh))
		devices.POST("/:id/reboot", operator, h.acsHandler.Act(services.ACSActionReboot))
		devices.POST("/:id/wifi/:index", operator, h.acsHandler.SetWiFi)
		devices.POST("/:id/wan", operator, h.acsHandler.AddWAN)
		devices.PUT("/:id/wan", operator, h.acsHandler.UpdateWAN)
		devices.DELETE("/:id/wan", operator, h.acsHandler.DeleteWAN)
	}
}
