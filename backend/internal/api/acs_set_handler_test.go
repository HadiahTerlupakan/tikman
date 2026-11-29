package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

func (e acsEnv) post(role models.UserRole, path, body string) *httptest.ResponseRecorder {
	h := &handlers{acsHandler: NewACSHandler(e.svc)}
	router := gin.New()
	pass := func(c *gin.Context) { c.Set("user_id", uuid.New()); c.Set("user_role", role) }
	h.registerACSRoutes(router.Group("/api/v1"), pass)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	return rec
}

func (e acsEnv) f609(t *testing.T) uuid.UUID {
	t.Helper()
	id := e.device(t, models.ACSStateActive)
	wlan := "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1."
	ppp := "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.2."
	for path, value := range map[string]string{
		wlan + "SSID": "Contoh-WiFi", wlan + "BeaconType": "WPAand11i", ppp + "Username": "pelanggan-001",
	} {
		require.NoError(t, e.db.Create(&models.ACSParameter{DeviceID: id, Path: path, Value: value}).Error)
	}
	return id
}

func TestACSSetRoutes_ViewerAndCSCannotSet(t *testing.T) {
	e := newACSEnv(t)
	id := e.f609(t).String()
	for _, role := range []models.UserRole{models.UserRoleViewer, models.UserRoleCS} {
		assert.Equal(t, http.StatusForbidden, e.post(role, "/api/v1/acs/devices/"+id+"/wifi/1", `{"ssid":"x"}`).Code)
		assert.Equal(t, http.StatusForbidden, e.post(role, "/api/v1/acs/devices/"+id+"/pppoe", `{"username":"u"}`).Code)
	}
}

func TestACSSetRoutes_TechnicianSetsWiFiAndPPPoE(t *testing.T) {
	e := newACSEnv(t)
	id := e.f609(t).String()
	rec := e.post(models.UserRoleTechnician, "/api/v1/acs/devices/"+id+"/wifi/1", `{"ssid":"Rumah-Baru","password":"kunci-baru-123"}`)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"kind":"set"`)
	assert.NotContains(t, rec.Body.String(), "kunci-baru-123")
	assert.NotContains(t, rec.Body.String(), "payload")

	rec = e.post(models.UserRoleTechnician, "/api/v1/acs/devices/"+id+"/pppoe", `{"path":"InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.2.","username":"pelanggan-002","password":"p"}`)
	assert.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
}

func TestACSSetHandler_InvalidChangeSaysWhy(t *testing.T) {
	e := newACSEnv(t)
	id := e.f609(t).String()
	rec := e.post(models.UserRoleAdmin, "/api/v1/acs/devices/"+id+"/wifi/1", `{"password":"pendek"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "8–63")
}

func TestACSSetHandler_MissingTargetIs422(t *testing.T) {
	e := newACSEnv(t)
	id := e.f609(t).String()
	assert.Equal(t, http.StatusUnprocessableEntity, e.post(models.UserRoleAdmin, "/api/v1/acs/devices/"+id+"/wifi/7", `{"ssid":"x"}`).Code)
}

func TestACSSetHandler_BadIndexOrBody(t *testing.T) {
	e := newACSEnv(t)
	id := e.f609(t).String()
	assert.Equal(t, http.StatusBadRequest, e.post(models.UserRoleAdmin, "/api/v1/acs/devices/"+id+"/wifi/abc", `{"ssid":"x"}`).Code)
	assert.Equal(t, http.StatusBadRequest, e.post(models.UserRoleAdmin, "/api/v1/acs/devices/"+id+"/pppoe", `not json`).Code)
}
