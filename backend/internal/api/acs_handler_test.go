package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/services"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type acsEnv struct {
	db  *gorm.DB
	svc *services.ACSDeviceService
}

func newACSEnv(t *testing.T) acsEnv {
	t.Helper()
	db := TestDB(t)
	wake := func(context.Context, uuid.UUID) error { return nil }
	svc := services.NewACSDeviceService(db, &acs.Store{DB: db, Key: testEncryptionKey}, wake,
		services.NewAuditService(db, zap.NewNop()), zap.NewNop())
	return acsEnv{db: db, svc: svc}
}

func (e acsEnv) device(t *testing.T, state models.ACSDeviceState) uuid.UUID {
	t.Helper()
	now := time.Now()
	d := models.ACSDevice{DeviceKey: "OUI-F609-" + uuid.NewString(), SerialNumber: "TEST00000020", State: state, LastInformAt: &now}
	require.NoError(t, e.db.Create(&d).Error)
	return d.ID
}

func (e acsEnv) do(role models.UserRole, method, path string) *httptest.ResponseRecorder {
	h := &handlers{acsHandler: NewACSHandler(e.svc)}
	router := gin.New()
	pass := func(c *gin.Context) { c.Set("user_id", uuid.New()); c.Set("user_role", role) }
	h.registerACSRoutes(router.Group("/api/v1"), pass)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestACSRoutes_ViewerCannotReboot(t *testing.T) {
	e := newACSEnv(t)
	id := e.device(t, models.ACSStateActive)
	for _, action := range []string{"reboot", "refresh"} {
		rec := e.do(models.UserRoleViewer, http.MethodPost, "/api/v1/acs/devices/"+id.String()+"/"+action)
		assert.Equal(t, http.StatusForbidden, rec.Code, action)
	}
	var n int64
	e.db.Model(&models.ACSTask{}).Count(&n)
	assert.Zero(t, n)
}

func TestACSRoutes_ViewerAndCSCanSummon(t *testing.T) {
	for _, role := range []models.UserRole{models.UserRoleViewer, models.UserRoleCS} {
		t.Run(string(role), func(t *testing.T) {
			e := newACSEnv(t)
			id := e.device(t, models.ACSStateActive)
			require.NoError(t, e.db.Create(&models.ACSParameter{DeviceID: id, Path: "InternetGatewayDevice.DeviceInfo.UpTime", Value: "42", UpdatedAt: time.Now()}).Error)
			rec := e.do(role, http.MethodPost, "/api/v1/acs/devices/"+id.String()+"/summon")
			require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), `"kind":"get"`)
		})
	}
}

func TestACSRoutes_TechnicianReboots(t *testing.T) {
	e := newACSEnv(t)
	id := e.device(t, models.ACSStateActive)
	rec := e.do(models.UserRoleTechnician, http.MethodPost, "/api/v1/acs/devices/"+id.String()+"/reboot")
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"woken":true`)
	assert.Contains(t, rec.Body.String(), `"kind":"reboot"`)
}

func TestACSRoutes_ListAndDetail(t *testing.T) {
	e := newACSEnv(t)
	id := e.device(t, models.ACSStateActive)
	rec := e.do(models.UserRoleCS, http.MethodGet, "/api/v1/acs/devices")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), id.String())

	rec = e.do(models.UserRoleCS, http.MethodGet, "/api/v1/acs/devices/"+id.String())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"summary"`)

	rec = e.do(models.UserRoleCS, http.MethodGet, "/api/v1/acs/devices/"+id.String()+"/parameters?prefix=InternetGatewayDevice.")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "[]", rec.Body.String())
}

func TestACSHandler_NotFound(t *testing.T) {
	e := newACSEnv(t)
	for _, path := range []string{"", "/parameters"} {
		rec := e.do(models.UserRoleAdmin, http.MethodGet, "/api/v1/acs/devices/"+uuid.NewString()+path)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
	}
	rec := e.do(models.UserRoleAdmin, http.MethodPost, "/api/v1/acs/devices/"+uuid.NewString()+"/summon")
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestACSHandler_QuarantinedIs409(t *testing.T) {
	e := newACSEnv(t)
	id := e.device(t, models.ACSStateQuarantined)
	rec := e.do(models.UserRoleAdmin, http.MethodPost, "/api/v1/acs/devices/"+id.String()+"/reboot")
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "Perangkat tidak aktif di ACS")
}

func TestACSHandler_BadID(t *testing.T) {
	e := newACSEnv(t)
	rec := e.do(models.UserRoleAdmin, http.MethodGet, "/api/v1/acs/devices/not-a-uuid")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = e.do(models.UserRoleAdmin, http.MethodPost, "/api/v1/acs/devices/not-a-uuid/summon")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
