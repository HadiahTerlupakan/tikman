package services

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const acsTestKey = "0123456789abcdef0123456789abcdef"

type acsWakes struct {
	ids []uuid.UUID
	err error
}

func (w *acsWakes) wake(_ context.Context, id uuid.UUID) error {
	w.ids = append(w.ids, id)
	return w.err
}

func newACSTestService(t *testing.T) (*ACSDeviceService, *gorm.DB, *acsWakes) {
	db := setupTestDB(t)
	w := &acsWakes{}
	store := &acs.Store{DB: db, Key: acsTestKey}
	return NewACSDeviceService(db, store, w.wake, NewAuditService(db, zap.NewNop()), zap.NewNop()), db, w
}

func seedACSDevice(t *testing.T, db *gorm.DB, serial string, informed time.Duration, state models.ACSDeviceState) *models.ACSDevice {
	at := time.Now().Add(-informed)
	d := &models.ACSDevice{DeviceKey: "OUI-F609-" + serial, OUI: "OUI", ProductClass: "F609", SerialNumber: serial, State: state, LastInformAt: &at}
	require.NoError(t, db.Create(d).Error)
	return d
}

func seedACSParams(t *testing.T, db *gorm.DB, id uuid.UUID, ps []models.ACSParameter) {
	for i := range ps {
		ps[i].DeviceID = id
		ps[i].UpdatedAt = time.Now()
	}
	require.NoError(t, db.Create(&ps).Error)
}

func TestList_RowsCarrySummaryColumns(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	fresh := seedACSDevice(t, db, "TEST00000001", 2*time.Minute, models.ACSStateActive)
	seedACSDevice(t, db, "TEST00000002", time.Hour, models.ACSStateActive)
	seedACSParams(t, db, fresh.ID, acsParams(
		igdWCD+"WANPPPConnection.2.Username", "pelanggan-001",
		igdPON+"RXPower", "92",
		igdLAN+"WLANConfiguration.1.SSID", "Contoh-WiFi",
	))

	queries := 0
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("count_queries", func(*gorm.DB) { queries++ }))
	rows, err := svc.List()
	require.NoError(t, err)
	assert.LessOrEqual(t, queries, 2)

	require.Len(t, rows, 2)
	byserial := map[string]ACSDeviceRow{}
	for _, r := range rows {
		byserial[r.SerialNumber] = r
	}
	r1, r2 := byserial["TEST00000001"], byserial["TEST00000002"]
	assert.True(t, r1.Online)
	assert.False(t, r2.Online)
	assert.Equal(t, "pelanggan-001", r1.PPPoEUsername)
	require.NotNil(t, r1.RxDBm)
	assert.InDelta(t, -20.4, *r1.RxDBm, 0.05)
	assert.Nil(t, r2.RxDBm)
}

func TestGet_UnknownIDIsNotFound(t *testing.T) {
	svc, _, _ := newACSTestService(t)
	_, err := svc.Get(uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotFound)
}

func TestGet_TasksNewestFirstCappedAt20(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000003", time.Minute, models.ACSStateActive)
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 25; i++ {
		task := models.ACSTask{DeviceID: d.ID, Kind: models.ACSTaskRefresh, Status: models.ACSTaskDone, CreatedAt: base.Add(time.Duration(i) * time.Minute), Payload: []byte(`{"x":1}`)}
		require.NoError(t, db.Create(&task).Error)
	}
	got, err := svc.Get(d.ID)
	require.NoError(t, err)
	require.Len(t, got.Tasks, 20)
	assert.True(t, got.Tasks[0].CreatedAt.After(got.Tasks[19].CreatedAt))
	assert.WithinDuration(t, base.Add(24*time.Minute), got.Tasks[0].CreatedAt, time.Second)
	assert.Nil(t, got.Tasks[0].Payload)
}

const acsSecretPath = igdLAN + "WLANConfiguration.1.PreSharedKey.1.KeyPassphrase"

func TestParameters_NeverReturnSecretValues(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000004", time.Minute, models.ACSStateActive)
	store := &acs.Store{DB: db, Key: acsTestKey}
	require.NoError(t, store.SaveValues(d.ID, []acs.ParamValue{{Name: acsSecretPath, Value: "rahasia-wifi-123"}}))
	var stored models.ACSParameter
	require.NoError(t, db.Where("path = ?", acsSecretPath).First(&stored).Error)
	require.True(t, stored.Secret)
	require.NotEmpty(t, stored.Value)

	ps, err := svc.Parameters(d.ID, "InternetGatewayDevice.LANDevice")
	require.NoError(t, err)
	require.Len(t, ps, 1)
	assert.True(t, ps[0].Secret)
	assert.Empty(t, ps[0].Value)

	detail, err := svc.Get(d.ID)
	require.NoError(t, err)
	raw, err := json.Marshal(detail)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), stored.Value)
	assert.NotContains(t, string(raw), "rahasia-wifi-123")
}

func TestParameters_PrefixFilters(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000005", time.Minute, models.ACSStateActive)
	ps := acsParams(
		igdLAN+"WLANConfiguration.2.SSID", "b",
		igdLAN+"WLANConfiguration.1.SSID", "a",
		"InternetGatewayDevice.DeviceInfo.UpTime", "1",
		"InternetGatewayDevice.LANDevice_X.Other", "underscore must not match as a wildcard",
	)
	for i := 0; i < 2100; i++ {
		ps = append(ps, models.ACSParameter{Path: fmt.Sprintf("InternetGatewayDevice.Bulk.%05d", i)})
	}
	seedACSParams(t, db, d.ID, ps)

	got, err := svc.Parameters(d.ID, "InternetGatewayDevice.LANDevice.")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, igdLAN+"WLANConfiguration.1.SSID", got[0].Path)

	got, err = svc.Parameters(d.ID, "InternetGatewayDevice.LANDevice_")
	require.NoError(t, err)
	require.Len(t, got, 1)

	got, err = svc.Parameters(d.ID, "")
	require.NoError(t, err)
	assert.Len(t, got, 2000)
}

// A row stored before the classifier knew its name says secret = false; the
// read side must still not hand its value to a viewer.
func TestParameters_SecretByNameEvenIfStoredPlain(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000006", time.Minute, models.ACSStateActive)
	path := igdLAN + "WLANConfiguration.1.X_ZTE-COM_RadiusKey"
	seedACSParams(t, db, d.ID, acsParams(path, "radius-rahasia"))

	ps, err := svc.Parameters(d.ID, igdLAN)
	require.NoError(t, err)
	require.Len(t, ps, 1)
	assert.True(t, ps[0].Secret)
	assert.Empty(t, ps[0].Value)
}
