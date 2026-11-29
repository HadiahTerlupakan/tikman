package acs

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
)

const testKey = "0123456789abcdef0123456789abcdef"

func testStore(t *testing.T) *Store {
	t.Helper()
	return &Store{DB: testDB(t), Key: testKey}
}

func hsgqInform(events ...string) *Inform {
	return &Inform{
		DeviceID: DeviceID{Manufacturer: "HSGQ", OUI: "001122", ProductClass: "HG6143D", SerialNumber: "HSGQ12345678"},
		Events:   events,
		ParameterList: []ParamValue{
			{Name: "InternetGatewayDevice.DeviceInfo.SoftwareVersion", Value: "V1.2.3", Type: "xsd:string"},
			{Name: "InternetGatewayDevice.ManagementServer.ConnectionRequestURL", Value: "http://10.12.8.20:7547/cr", Type: "xsd:string"},
		},
	}
}

func TestUpsertFromInform_NewThenExisting(t *testing.T) {
	s := testStore(t)
	d, created, err := s.UpsertFromInform(hsgqInform("0 BOOTSTRAP", "1 BOOT"), "10.12.8.20")
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, "001122-HG6143D-HSGQ12345678", d.DeviceKey)
	assert.Equal(t, "tr098", d.DataModel)
	assert.Equal(t, "V1.2.3", d.SoftwareVersion)
	assert.Equal(t, "http://10.12.8.20:7547/cr", d.CRURL)
	assert.Equal(t, models.ACSStateQuarantined, d.State)
	require.NotNil(t, d.LastBootAt)
	firstInform := *d.LastInformAt

	time.Sleep(5 * time.Millisecond)
	d2, created, err := s.UpsertFromInform(hsgqInform("2 PERIODIC"), "10.12.8.21")
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, d.ID, d2.ID)
	assert.True(t, d2.LastInformAt.After(firstInform))
	assert.Equal(t, "10.12.8.21", d2.RemoteIP)

	var events int64
	s.DB.Model(&models.ACSEvent{}).Where("device_id = ?", d.ID).Count(&events)
	assert.EqualValues(t, 2, events)
	var params int64
	s.DB.Model(&models.ACSParameter{}).Where("device_id = ?", d.ID).Count(&params)
	assert.EqualValues(t, 2, params, "inform parameters stored once each")
}

func TestUpsertLinksONT(t *testing.T) {
	s := testStore(t)
	ontID := addONT(t, s.DB, 1, "HSGQ12345678")
	d, _, err := s.UpsertFromInform(hsgqInform("1 BOOT"), "10.0.0.1")
	require.NoError(t, err)
	require.NotNil(t, d.ONTID)
	assert.Equal(t, ontID, *d.ONTID)
}

func TestSaveValuesEncryptsSecrets(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, err)
	key := "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.PreSharedKey.1.KeyPassphrase"
	ssid := "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID"
	require.NoError(t, s.SaveValues(d.ID, []ParamValue{{Name: key, Value: "rahasia123"}, {Name: ssid, Value: "SBL"}, {Name: "InternetGatewayDevice.X.Password", Value: ""}}))

	var p models.ACSParameter
	require.NoError(t, s.DB.First(&p, "device_id = ? AND path = ?", d.ID, key).Error)
	assert.True(t, p.Secret)
	assert.NotEqual(t, "rahasia123", p.Value)
	plain, err := utils.Decrypt(p.Value, testKey)
	require.NoError(t, err)
	assert.Equal(t, "rahasia123", plain)

	p = models.ACSParameter{} // First adds a populated model's primary key to the query
	require.NoError(t, s.DB.First(&p, "device_id = ? AND path = ?", d.ID, ssid).Error)
	assert.False(t, p.Secret)
	assert.Equal(t, "SBL", p.Value)

	p = models.ACSParameter{}
	require.NoError(t, s.DB.First(&p, "device_id = ? AND path = ?", d.ID, "InternetGatewayDevice.X.Password").Error)
	assert.True(t, p.Secret)
	assert.Equal(t, "", p.Value)
}

func TestSaveNamesKeepsValues(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, err)
	path := "InternetGatewayDevice.DeviceInfo.SoftwareVersion"
	require.NoError(t, s.SaveNames(d.ID, []ParamInfo{{Name: path}, {Name: "InternetGatewayDevice.LANDevice.", Writable: true}}))

	var p models.ACSParameter
	require.NoError(t, s.DB.First(&p, "device_id = ? AND path = ?", d.ID, path).Error)
	assert.Equal(t, "V1.2.3", p.Value, "names do not erase values")
	require.NotNil(t, p.Writable)
	assert.False(t, *p.Writable)
}

func TestCredentials(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.SetCredentials(d.ID, "acs-HSGQ12345678", "pw1", "cr-HSGQ12345678", "pw2"))

	got, err := s.DeviceByUsername("acs-HSGQ12345678")
	require.NoError(t, err)
	assert.Equal(t, models.ACSStateActive, got.State)
	assert.NotEqual(t, "pw1", got.CWMPPasswordEnc)
	pw, err := s.DevicePassword(got)
	require.NoError(t, err)
	assert.Equal(t, "pw1", pw)
	crPw, err := s.CRPassword(got)
	require.NoError(t, err)
	assert.Equal(t, "pw2", crPw)

	_, err = s.DeviceByUsername("nobody")
	assert.Error(t, err)
	_, err = s.DeviceByUsername("")
	assert.Error(t, err, "empty username never matches a device")
}

func TestTaskLifecycle(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.Enqueue(d.ID, models.ACSTaskReboot, nil))
	time.Sleep(5 * time.Millisecond)
	require.NoError(t, s.Enqueue(d.ID, models.ACSTaskGet, map[string]any{"names": []string{"A"}}))

	task, err := s.NextTask(d.ID)
	require.NoError(t, err)
	require.NotNil(t, task)
	assert.Equal(t, models.ACSTaskReboot, task.Kind, "oldest first")
	assert.Equal(t, models.ACSTaskSent, task.Status)
	assert.Equal(t, 1, task.Attempts)

	for attempt := 1; attempt <= maxTaskAttempts; attempt++ {
		require.NoError(t, s.FailTask(task.ID, "9002", "internal", true))
		var got models.ACSTask
		require.NoError(t, s.DB.First(&got, "id = ?", task.ID).Error)
		if attempt < maxTaskAttempts {
			assert.Equal(t, models.ACSTaskQueued, got.Status, "attempt %d retries", attempt)
			task, err = s.NextTask(d.ID)
			require.NoError(t, err)
			require.Equal(t, models.ACSTaskReboot, task.Kind)
			continue
		}
		assert.Equal(t, models.ACSTaskFailed, got.Status)
		assert.Equal(t, "9002", got.FaultCode)
	}

	next, err := s.NextTask(d.ID)
	require.NoError(t, err)
	require.NotNil(t, next)
	assert.Equal(t, models.ACSTaskGet, next.Kind)
	require.NoError(t, s.FinishTask(next.ID))
	var done models.ACSTask
	require.NoError(t, s.DB.First(&done, "id = ?", next.ID).Error)
	assert.Equal(t, models.ACSTaskDone, done.Status)
	assert.NotNil(t, done.DoneAt)

	none, err := s.NextTask(d.ID)
	require.NoError(t, err)
	assert.Nil(t, none)
}

func TestFailTaskNoRetry(t *testing.T) {
	s := testStore(t)
	d, _, _ := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, s.Enqueue(d.ID, models.ACSTaskSet, nil))
	task, _ := s.NextTask(d.ID)
	require.NoError(t, s.FailTask(task.ID, "9005", "Invalid parameter name", false))
	var got models.ACSTask
	require.NoError(t, s.DB.First(&got, "id = ?", task.ID).Error)
	assert.Equal(t, models.ACSTaskFailed, got.Status)
	assert.Equal(t, "Invalid parameter name", got.FaultString)
}

func TestNextTaskExpires(t *testing.T) {
	s := testStore(t)
	d, _, _ := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	old := models.ACSTask{DeviceID: d.ID, Kind: models.ACSTaskReboot, CreatedAt: time.Now().Add(-25 * time.Hour)}
	require.NoError(t, s.DB.Create(&old).Error)

	task, err := s.NextTask(d.ID)
	require.NoError(t, err)
	assert.Nil(t, task)
	var got models.ACSTask
	require.NoError(t, s.DB.First(&got, "id = ?", old.ID).Error)
	assert.Equal(t, models.ACSTaskExpired, got.Status)
}

func TestRequeueSent(t *testing.T) {
	s := testStore(t)
	d, _, _ := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, s.Enqueue(d.ID, models.ACSTaskReboot, nil))
	_, err := s.NextTask(d.ID)
	require.NoError(t, err)

	n, err := s.RequeueSent()
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
	task, err := s.NextTask(d.ID)
	require.NoError(t, err)
	require.NotNil(t, task, "a task left sent by a stopped acsd runs again")
}

// A replayed AddObject could make a second instance, so a restart fails it.
func TestRequeueSentFailsAddObject(t *testing.T) {
	s := testStore(t)
	d, _, _ := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, s.Enqueue(d.ID, models.ACSTaskAddObject, map[string]string{"path": "InternetGatewayDevice.X."}))
	_, err := s.NextTask(d.ID)
	require.NoError(t, err)

	n, err := s.RequeueSent()
	require.NoError(t, err)
	assert.Zero(t, n)
	var task models.ACSTask
	require.NoError(t, s.DB.First(&task, "device_id = ?", d.ID).Error)
	assert.Equal(t, models.ACSTaskFailed, task.Status)
	assert.Contains(t, task.FaultString, "periksa daftar WAN")
}

func TestPurgeEvents(t *testing.T) {
	s := testStore(t)
	d, _, _ := s.UpsertFromInform(hsgqInform(), "10.0.0.1")
	require.NoError(t, s.DB.Create(&models.ACSEvent{DeviceID: d.ID, At: time.Now().Add(-31 * 24 * time.Hour)}).Error)
	n, err := s.PurgeEvents(time.Now().Add(-30 * 24 * time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
	var left int64
	s.DB.Model(&models.ACSEvent{}).Count(&left)
	assert.EqualValues(t, 1, left)
}

func TestIsSecret(t *testing.T) {
	secret := []string{
		"InternetGatewayDevice.ManagementServer.Password",
		"Device.WiFi.AccessPoint.1.Security.KeyPassphrase",
		"Device.WiFi.AccessPoint.1.Security.SAEPassphrase",
		"Device.WiFi.AccessPoint.1.Security.PreSharedKey",
		"Device.WiFi.AccessPoint.1.Security.RadiusSecret",
		"InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.WEPKey.1.WEPKey",
		"InternetGatewayDevice.X_ZTE-COM_WLAN.1.X_ZTE-COM_PSK",
		"InternetGatewayDevice.WANDevice.1.X_HSGQ_pppPassword",
		// A ZTE F609 stores its WPA-Enterprise RADIUS shared secret here.
		"InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.X_ZTE-COM_RadiusKey",
	}
	for _, p := range secret {
		assert.True(t, IsSecret(p), p)
	}
	plain := []string{
		"InternetGatewayDevice.ManagementServer.ParameterKey",
		"InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID",
		"Device.WiFi.AccessPoint.1.Security.ModeEnabled",
		"InternetGatewayDevice.Services.VoiceService.1.VoiceProfile.1.X_00D0D0_H248.X_00D0D0_InitPublicKey",
	}
	for _, p := range plain {
		assert.False(t, IsSecret(p), p)
	}
}

func TestDedupeParamsLastWins(t *testing.T) {
	got := dedupeValues([]ParamValue{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}, {Name: "A", Value: "3"}})
	assert.Equal(t, []ParamValue{{Name: "A", Value: "3"}, {Name: "B", Value: "2"}}, got)
	names := dedupeNames([]ParamInfo{{Name: "A"}, {Name: "A", Writable: true}})
	assert.Equal(t, []ParamInfo{{Name: "A", Writable: true}}, names)
}
