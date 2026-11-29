package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/middleware"
	"github.com/tikman/olt-provisioning/internal/services"
)

// ACSHandler serves the devices acsd manages.
type ACSHandler struct {
	svc *services.ACSDeviceService
}

// NewACSHandler builds the handler.
func NewACSHandler(svc *services.ACSDeviceService) *ACSHandler {
	return &ACSHandler{svc: svc}
}

func acsID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID perangkat tidak valid"})
		return uuid.Nil, false
	}
	return id, true
}

func acsError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrACSDeviceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Perangkat ACS tidak ditemukan"})
	case errors.Is(err, services.ErrACSDeviceNotActive):
		c.JSON(http.StatusConflict, gin.H{"error": "Perangkat tidak aktif di ACS"})
	case errors.Is(err, services.ErrACSInvalidChange):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrACSTargetMissing):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrACSUnknownAction):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Aksi tidak dikenal"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membaca data ACS"})
	}
}

// List returns every ACS device.
func (h *ACSHandler) List(c *gin.Context) {
	rows, err := h.svc.List()
	if err != nil {
		acsError(c, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}

// Get returns one device's detail.
func (h *ACSHandler) Get(c *gin.Context) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	detail, err := h.svc.Get(id)
	if err != nil {
		acsError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// Parameters returns a device's stored parameters under ?prefix=.
func (h *ACSHandler) Parameters(c *gin.Context) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	params, err := h.svc.Parameters(id, c.Query("prefix"))
	if err != nil {
		acsError(c, err)
		return
	}
	c.JSON(http.StatusOK, params)
}

// Act returns a handler running one action on the device in :id.
func (h *ACSHandler) Act(action services.ACSAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := acsID(c)
		if !ok {
			return
		}
		actor, _ := middleware.GetUserID(c)
		res, err := h.svc.Act(c.Request.Context(), id, action, actor)
		if err != nil {
			acsError(c, err)
			return
		}
		c.JSON(http.StatusAccepted, res)
	}
}

// SetWiFi changes the SSID in :index.
func (h *ACSHandler) SetWiFi(c *gin.Context) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	var change services.ACSWifiChange
	if err != nil || c.ShouldBindJSON(&change) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Permintaan tidak valid"})
		return
	}
	actor, _ := middleware.GetUserID(c)
	h.respondSet(c)(h.svc.SetWiFi(c.Request.Context(), id, index, change, actor))
}

// SetPPPoE changes the device's PPPoE account.
func (h *ACSHandler) SetPPPoE(c *gin.Context) {
	id, ok := acsID(c)
	if !ok {
		return
	}
	var change services.ACSPPPoEChange
	if c.ShouldBindJSON(&change) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Permintaan tidak valid"})
		return
	}
	actor, _ := middleware.GetUserID(c)
	h.respondSet(c)(h.svc.SetPPPoE(c.Request.Context(), id, change, actor))
}

func (h *ACSHandler) respondSet(c *gin.Context) func(*services.ACSActionResult, error) {
	return func(res *services.ACSActionResult, err error) {
		if err != nil {
			acsError(c, err)
			return
		}
		c.JSON(http.StatusAccepted, res)
	}
}
