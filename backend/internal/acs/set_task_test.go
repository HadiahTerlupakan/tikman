package acs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
)

const (
	setSSIDPath = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID"
	setKeyPath  = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.PreSharedKey.1.KeyPassphrase"
)

// A WiFi or PPPoE password waits in acs_tasks encrypted; only the RPC on the
// wire carries it in clear.
func TestSession_SetDecryptsSecretValues(t *testing.T) {
	s := testStore(t)
	enc, err := utils.Encrypt("kunci-baru-123", testKey)
	require.NoError(t, err)
	d := deviceWithTask(t, s, models.ACSTaskSet, map[string]any{"params": []map[string]any{
		{"name": setSSIDPath, "value": "Rumah-Baru", "type": "xsd:string"},
		{"name": setKeyPath, "value": enc, "type": "xsd:string", "secret": true},
	}})
	var inner string
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string { inner = req.Inner; return "" }

	assert.Equal(t, []string{"SetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Contains(t, inner, "kunci-baru-123")
	assert.NotContains(t, inner, enc)
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

// The page reads the stored tree; a set the CPE accepted must show there
// without waiting for a refresh, and its secret stays encrypted at rest.
func TestSession_AcceptedSetUpdatesStoredTree(t *testing.T) {
	s := testStore(t)
	enc, err := utils.Encrypt("kunci-baru-123", testKey)
	require.NoError(t, err)
	d := deviceWithTask(t, s, models.ACSTaskSet, map[string]any{"params": []map[string]any{
		{"name": setSSIDPath, "value": "Rumah-Baru", "type": "xsd:string"},
		{"name": setKeyPath, "value": enc, "type": "xsd:string", "secret": true},
	}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.run(t, informXML(testSerial))

	var ssid, key models.ACSParameter
	require.NoError(t, s.DB.First(&ssid, "device_id = ? AND path = ?", d.ID, setSSIDPath).Error)
	assert.Equal(t, "Rumah-Baru", ssid.Value)
	require.NoError(t, s.DB.First(&key, "device_id = ? AND path = ?", d.ID, setKeyPath).Error)
	assert.True(t, key.Secret)
	plain, err := utils.Decrypt(key.Value, testKey)
	require.NoError(t, err)
	assert.Equal(t, "kunci-baru-123", plain)
}

func TestSession_SetWithUndecryptableSecretFails(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskSet, map[string]any{"params": []map[string]any{
		{"name": setKeyPath, "value": "not-ciphertext", "type": "xsd:string", "secret": true},
	}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	assert.Empty(t, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskFailed, taskOf(t, s, d.ID).Status)
}
