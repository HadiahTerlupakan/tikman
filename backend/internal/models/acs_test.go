package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/clause"
)

func TestACSModels_Migrate(t *testing.T) {
	db := csTestDB(t)

	device := ACSDevice{DeviceKey: "001122-HG6143D-HSGQ12345678", SerialNumber: "HSGQ12345678"}
	require.NoError(t, db.Create(&device).Error)
	assert.Equal(t, ACSStateQuarantined, device.State)

	dup := ACSDevice{DeviceKey: device.DeviceKey}
	assert.Error(t, db.Create(&dup).Error, "device_key must be unique")

	upsert := clause.OnConflict{UpdateAll: true}
	for _, value := range []string{"a", "b"} {
		p := ACSParameter{DeviceID: device.ID, Path: "Device.X", Value: value}
		require.NoError(t, db.Clauses(upsert).Create(&p).Error)
	}
	var params []ACSParameter
	require.NoError(t, db.Find(&params).Error)
	require.Len(t, params, 1)
	assert.Equal(t, "b", params[0].Value)

	task := ACSTask{DeviceID: device.ID, Kind: ACSTaskReboot}
	require.NoError(t, db.Create(&task).Error)
	var got ACSTask
	require.NoError(t, db.First(&got, "id = ?", task.ID).Error)
	assert.Equal(t, ACSTaskQueued, got.Status)
}
