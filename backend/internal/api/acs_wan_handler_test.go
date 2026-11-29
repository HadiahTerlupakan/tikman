package api

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

const (
	wanWCD  = "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1."
	wanPPP2 = wanWCD + "WANPPPConnection.2."
	wanTR   = wanWCD + "WANIPConnection.1."

	newPPPoE  = `{"type":"pppoe","mode":"route","name":"INTERNET2","enabled":true,"vlan_id":300,"service":"INTERNET","nat":true,"username":"pelanggan-002","password":"rahasia-ppp"}`
	editPPP2  = `{"path":"` + wanPPP2 + `","type":"pppoe","mode":"route","name":"PPP","enabled":true,"vlan_id":218,"service":"INTERNET","nat":true,"username":"pelanggan-001","password":"rahasia-baru"}`
	onTR069VL = `{"type":"pppoe","mode":"bridge","name":"X","vlan_id":1012,"service":"OTHER"}`
)

// wanDevice is the F609 with its TR-069 management WAN and a PPPoE WAN.
func (e acsEnv) wanDevice(t *testing.T, state models.ACSDeviceState) uuid.UUID {
	t.Helper()
	id := e.f609(t)
	for path, value := range map[string]string{
		wanTR + "Name": "omci_ipv4_dhcp_2", wanTR + "X_ZTE-COM_ServiceList": "VoIP_TR069", wanTR + "X_ZTE-COM_VLANID": "1012",
		wanPPP2 + "Name": "PPP", wanPPP2 + "X_ZTE-COM_VLANID": "217",
	} {
		require.NoError(t, e.db.Create(&models.ACSParameter{DeviceID: id, Path: path, Value: value}).Error)
	}
	if state != models.ACSStateActive {
		require.NoError(t, e.db.Model(&models.ACSDevice{}).Where("id = ?", id).Update("state", state).Error)
	}
	return id
}

func wanURL(id uuid.UUID) string { return "/api/v1/acs/devices/" + id.String() + "/wan" }

func deleteURL(id uuid.UUID, path string) string {
	return wanURL(id) + "?path=" + url.QueryEscape(path)
}

func TestACSWanRoutes_ViewerAndCSCannotChange(t *testing.T) {
	e := newACSEnv(t)
	id := e.wanDevice(t, models.ACSStateActive)
	for _, role := range []models.UserRole{models.UserRoleViewer, models.UserRoleCS} {
		assert.Equal(t, http.StatusForbidden, e.send(role, http.MethodPost, wanURL(id), newPPPoE).Code)
		assert.Equal(t, http.StatusForbidden, e.send(role, http.MethodPut, wanURL(id), editPPP2).Code)
		assert.Equal(t, http.StatusForbidden, e.send(role, http.MethodDelete, deleteURL(id, wanPPP2), "").Code)
	}
	var n int64
	require.NoError(t, e.db.Model(&models.ACSTask{}).Count(&n).Error)
	assert.Zero(t, n)
}

func TestACSWanRoutes_TechnicianAddsEditsDeletes(t *testing.T) {
	e := newACSEnv(t)
	id := e.wanDevice(t, models.ACSStateActive)
	for _, c := range []struct{ method, url, body, kind string }{
		{http.MethodPost, wanURL(id), newPPPoE, `"kind":"add_object"`},
		{http.MethodPut, wanURL(id), editPPP2, `"kind":"set"`},
		{http.MethodDelete, deleteURL(id, wanPPP2), "", `"kind":"delete_object"`},
	} {
		rec := e.send(models.UserRoleTechnician, c.method, c.url, c.body)
		require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), c.kind)
		assert.NotContains(t, rec.Body.String(), "rahasia")
		assert.NotContains(t, rec.Body.String(), "payload")
	}
}

func TestACSWanHandler_InvalidSaysWhy(t *testing.T) {
	e := newACSEnv(t)
	id := e.wanDevice(t, models.ACSStateActive)
	rec := e.send(models.UserRoleAdmin, http.MethodPost, wanURL(id), onTR069VL)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "TR069")

	rec = e.send(models.UserRoleAdmin, http.MethodDelete, deleteURL(id, wanTR), "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "TR069")

	assert.Equal(t, http.StatusBadRequest, e.send(models.UserRoleAdmin, http.MethodPost, wanURL(id), `not json`).Code)
	assert.Equal(t, http.StatusBadRequest, e.send(models.UserRoleAdmin, http.MethodPut, wanURL(id), `not json`).Code)
}

func TestACSWanHandler_UnknownPathIs422(t *testing.T) {
	e := newACSEnv(t)
	id := e.wanDevice(t, models.ACSStateActive)
	unknown := wanWCD + "WANPPPConnection.9."
	body := `{"path":"` + unknown + `","type":"pppoe","mode":"route","name":"PPP","service":"INTERNET","username":"u"}`
	assert.Equal(t, http.StatusUnprocessableEntity, e.send(models.UserRoleAdmin, http.MethodPut, wanURL(id), body).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, e.send(models.UserRoleAdmin, http.MethodDelete, deleteURL(id, unknown), "").Code)
	assert.Equal(t, http.StatusUnprocessableEntity, e.send(models.UserRoleAdmin, http.MethodDelete, wanURL(id), "").Code)
}

func TestACSWanHandler_QuarantinedIs409(t *testing.T) {
	e := newACSEnv(t)
	id := e.wanDevice(t, models.ACSStateQuarantined)
	assert.Equal(t, http.StatusConflict, e.send(models.UserRoleAdmin, http.MethodPost, wanURL(id), newPPPoE).Code)
	assert.Equal(t, http.StatusConflict, e.send(models.UserRoleAdmin, http.MethodPut, wanURL(id), editPPP2).Code)
	assert.Equal(t, http.StatusConflict, e.send(models.UserRoleAdmin, http.MethodDelete, deleteURL(id, wanPPP2), "").Code)
}
