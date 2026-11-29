package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
	"gorm.io/gorm"
)

type setParam struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Type   string `json:"type"`
	Secret bool   `json:"secret"`
}

func setTaskParams(t *testing.T, db *gorm.DB, id uuid.UUID) (models.ACSTask, map[string]setParam) {
	t.Helper()
	tasks := acsTasks(t, db, id)
	require.Len(t, tasks, 1)
	assert.Equal(t, models.ACSTaskSet, tasks[0].Kind)
	var p struct {
		Params []setParam `json:"params"`
	}
	require.NoError(t, json.Unmarshal(tasks[0].Payload, &p))
	out := map[string]setParam{}
	for _, sp := range p.Params {
		out[sp.Name] = sp
	}
	return tasks[0], out
}

func seedF609(t *testing.T, db *gorm.DB, state models.ACSDeviceState) *models.ACSDevice {
	d := seedACSDevice(t, db, "TEST00000040", time.Minute, state)
	seedACSParams(t, db, d.ID, zteF609Params())
	return d
}

func strp(s string) *string { return &s }
func boolp(b bool) *bool    { return &b }

func TestSetWiFi_QueuesEncryptedSetAndWakes(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)

	res, err := svc.SetWiFi(context.Background(), d.ID, 1,
		ACSWifiChange{SSID: strp("Rumah-Baru"), Password: strp("kunci-baru-123"), Enabled: boolp(false)}, uuid.New())
	require.NoError(t, err)
	assert.True(t, res.Woken)
	assert.Equal(t, []uuid.UUID{d.ID}, w.ids)

	task, ps := setTaskParams(t, db, d.ID)
	assert.Equal(t, res.Task.ID, task.ID)
	assert.NotContains(t, string(task.Payload), "kunci-baru-123")
	wlan := igdLAN + "WLANConfiguration.1."
	assert.Equal(t, setParam{Name: wlan + "SSID", Value: "Rumah-Baru", Type: "xsd:string"}, ps[wlan+"SSID"])
	assert.Equal(t, setParam{Name: wlan + "Enable", Value: "0", Type: "xsd:boolean"}, ps[wlan+"Enable"])
	key := ps[wlan+"PreSharedKey.1.KeyPassphrase"]
	require.True(t, key.Secret)
	plain, err := utils.Decrypt(key.Value, acsTestKey)
	require.NoError(t, err)
	assert.Equal(t, "kunci-baru-123", plain)

	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_set_wifi", logs[0].Action)
	assert.Contains(t, string(logs[0].NewValue), "Rumah-Baru")
	assert.Contains(t, string(logs[0].OldValue), "Contoh-WiFi")
	assert.NotContains(t, string(logs[0].NewValue), "kunci-baru-123")
}

func TestSetWiFi_OnlyChangedFields(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	_, err := svc.SetWiFi(context.Background(), d.ID, 1, ACSWifiChange{SSID: strp("Rumah-Baru")}, uuid.New())
	require.NoError(t, err)
	_, ps := setTaskParams(t, db, d.ID)
	assert.Len(t, ps, 1)
}

func TestSetWiFi_Validation(t *testing.T) {
	cases := map[string]ACSWifiChange{
		"nothing":            {},
		"empty ssid":         {SSID: strp("")},
		"ssid over 32 bytes": {SSID: strp(strings.Repeat("a", 33))},
		"ssid control char":  {SSID: strp("a\nb")},
		"password too short": {Password: strp("1234567")},
		"password too long":  {Password: strp(strings.Repeat("a", 64))},
		"password non-ascii": {Password: strp("kunci€rahasia")},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			svc, db, w := newACSTestService(t)
			d := seedF609(t, db, models.ACSStateActive)
			_, err := svc.SetWiFi(context.Background(), d.ID, 1, change, uuid.New())
			assert.ErrorIs(t, err, ErrACSInvalidChange)
			assert.Empty(t, acsTasks(t, db, d.ID))
			assert.Empty(t, w.ids)
		})
	}
}

func TestSetWiFi_UnknownIndex(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	_, err := svc.SetWiFi(context.Background(), d.ID, 9, ACSWifiChange{SSID: strp("x")}, uuid.New())
	assert.ErrorIs(t, err, ErrACSTargetMissing)
}

// A password on an open SSID would be stored and do nothing: the customer
// would believe the network is locked.
func TestSetWiFi_PasswordOnOpenSSIDRefused(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	require.NoError(t, db.Model(&models.ACSParameter{}).
		Where("device_id = ? AND path = ?", d.ID, igdLAN+"WLANConfiguration.1.BeaconType").Update("value", "Basic").Error)
	_, err := svc.SetWiFi(context.Background(), d.ID, 1, ACSWifiChange{Password: strp("kunci-baru-123")}, uuid.New())
	assert.ErrorIs(t, err, ErrACSInvalidChange)
	assert.Empty(t, acsTasks(t, db, d.ID))
}

func TestSetPPPoE_QueuesUsernameAndEncryptedPassword(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)

	_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: igdWCD + "WANPPPConnection.2.", Username: "pelanggan-002", Password: "rahasia-ppp"}, uuid.New())
	require.NoError(t, err)

	task, ps := setTaskParams(t, db, d.ID)
	assert.NotContains(t, string(task.Payload), "rahasia-ppp")
	ppp := igdWCD + "WANPPPConnection.2."
	assert.Equal(t, "pelanggan-002", ps[ppp+"Username"].Value)
	pass := ps[ppp+"Password"]
	require.True(t, pass.Secret)
	plain, err := utils.Decrypt(pass.Value, acsTestKey)
	require.NoError(t, err)
	assert.Equal(t, "rahasia-ppp", plain)

	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_set_pppoe", logs[0].Action)
	assert.Contains(t, string(logs[0].OldValue), "pelanggan-001")
	assert.NotContains(t, string(logs[0].NewValue), "rahasia-ppp")
}

func TestSetPPPoE_KeepsPasswordWhenEmpty(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: igdWCD + "WANPPPConnection.2.", Username: "pelanggan-002"}, uuid.New())
	require.NoError(t, err)
	_, ps := setTaskParams(t, db, d.ID)
	assert.Len(t, ps, 1)
}

func TestSetPPPoE_Validation(t *testing.T) {
	for name, change := range map[string]ACSPPPoEChange{
		"empty username":    {Path: igdWCD + "WANPPPConnection.2.", Username: ""},
		"username spaces":   {Path: igdWCD + "WANPPPConnection.2.", Username: "pelanggan 002"},
		"username too long": {Path: igdWCD + "WANPPPConnection.2.", Username: strings.Repeat("u", 65)},
		"password too long": {Path: igdWCD + "WANPPPConnection.2.", Username: "u", Password: strings.Repeat("p", 65)},
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedF609(t, db, models.ACSStateActive)
			_, err := svc.SetPPPoE(context.Background(), d.ID, change, uuid.New())
			assert.ErrorIs(t, err, ErrACSInvalidChange)
			assert.Empty(t, acsTasks(t, db, d.ID))
		})
	}
}

func TestSetPPPoE_NoPPPConnection(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000041", time.Minute, models.ACSStateActive)
	seedACSParams(t, db, d.ID, acsParams("Device.DeviceInfo.UpTime", "5"))
	_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Username: "u"}, uuid.New())
	assert.ErrorIs(t, err, ErrACSTargetMissing)
}

func TestSet_QuarantinedRefused(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateQuarantined)
	_, err := svc.SetWiFi(context.Background(), d.ID, 1, ACSWifiChange{SSID: strp("x")}, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	_, err = svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: igdWCD + "WANPPPConnection.2.", Username: "u"}, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	assert.Empty(t, acsTasks(t, db, d.ID))
	assert.Empty(t, w.ids)
}

// The operator edits the connection they clicked, never "the first one".
func TestSetPPPoE_WritesTheChosenConnection(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	seedACSParams(t, db, d.ID, acsParams(
		igdWCD+"WANPPPConnection.3.Name", "VOIP",
		igdWCD+"WANPPPConnection.3.Username", "voip-001",
	))
	_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: igdWCD + "WANPPPConnection.3.", Username: "voip-002"}, uuid.New())
	require.NoError(t, err)
	_, ps := setTaskParams(t, db, d.ID)
	assert.Equal(t, "voip-002", ps[igdWCD+"WANPPPConnection.3.Username"].Value)
	assert.NotContains(t, ps, igdWCD+"WANPPPConnection.2.Username")
}

func TestSetPPPoE_RefusesPathsThatAreNotAPPPConnection(t *testing.T) {
	for name, path := range map[string]string{
		"missing":     "",
		"ip wan":      igdWCD + "WANIPConnection.1.",
		"wifi":        igdLAN + "WLANConfiguration.1.",
		"unknown ppp": igdWCD + "WANPPPConnection.9.",
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedF609(t, db, models.ACSStateActive)
			_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: path, Username: "u"}, uuid.New())
			assert.ErrorIs(t, err, ErrACSTargetMissing)
			assert.Empty(t, acsTasks(t, db, d.ID))
		})
	}
}

// Rewriting the management WAN would cut the ACS off from the device.
func TestSetPPPoE_RefusesTheTR069Connection(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	seedACSParams(t, db, d.ID, acsParams(
		igdWCD+"WANPPPConnection.1.Name", "1_TR069_R_VID_1012",
		igdWCD+"WANPPPConnection.1.Username", "mgmt",
	))
	_, err := svc.SetPPPoE(context.Background(), d.ID, ACSPPPoEChange{Path: igdWCD + "WANPPPConnection.1.", Username: "u"}, uuid.New())
	assert.ErrorIs(t, err, ErrACSInvalidChange)
	assert.Empty(t, acsTasks(t, db, d.ID))
}
