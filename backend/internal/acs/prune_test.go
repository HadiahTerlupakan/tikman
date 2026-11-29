package acs

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

const (
	pruneHost1 = "InternetGatewayDevice.LANDevice.1.Hosts.Host.1."
	pruneVendr = "InternetGatewayDevice.X_Y."
	pruneUp    = "InternetGatewayDevice.DeviceInfo.UpTime"
)

func storedPaths(t *testing.T, s *Store, id uuid.UUID) []string {
	t.Helper()
	var paths []string
	require.NoError(t, s.DB.Model(&models.ACSParameter{}).Where("device_id = ?", id).Order("path").Pluck("path", &paths).Error)
	return paths
}

func gpvAnswer(names ...string) string {
	body := `<cwmp:GetParameterValuesResponse><ParameterList>`
	for _, n := range names {
		body += `<ParameterValueStruct><Name>` + n + `</Name><Value xsi:type="xsd:string">v</Value></ParameterValueStruct>`
	}
	return body + `</ParameterList></cwmp:GetParameterValuesResponse>`
}

func seedPaths(t *testing.T, s *Store, id uuid.UUID, paths ...string) {
	t.Helper()
	ps := make([]ParamValue, len(paths))
	for i, p := range paths {
		ps[i] = ParamValue{Name: p, Value: "old", Type: xsdString}
	}
	require.NoError(t, s.SaveValues(id, ps))
}

// A partial path in a get is the whole of that subtree: a stored row under it
// that the CPE no longer reports (a LAN host that left) is dropped. Rows that
// only look alike to an unescaped LIKE, and leaf names, are kept.
func TestSession_GetPrunesPartialPaths(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskGet, map[string]any{"names": []string{pruneHost1, pruneVendr, pruneUp}})
	seedPaths(t, s, d.ID,
		pruneHost1+"HostName", pruneHost1+"Gone",
		"InternetGatewayDevice.LANDevice.1.Hosts.Host.10.HostName",
		pruneVendr+"Old", "InternetGatewayDevice.XaY.Keep",
		"InternetGatewayDevice.DeviceInfo.UpTimeExtra",
	)
	require.NoError(t, s.SaveNames(d.ID, []ParamInfo{{Name: pruneHost1}}))
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string { return gpvAnswer(pruneHost1+"HostName", pruneUp) }

	assert.Equal(t, []string{"GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
	paths := storedPaths(t, s, d.ID)
	assert.NotContains(t, paths, pruneHost1+"Gone")
	assert.NotContains(t, paths, pruneVendr+"Old")
	for _, kept := range []string{
		pruneHost1, pruneHost1 + "HostName", pruneUp,
		"InternetGatewayDevice.LANDevice.1.Hosts.Host.10.HostName",
		"InternetGatewayDevice.XaY.Keep",
		"InternetGatewayDevice.DeviceInfo.UpTimeExtra",
		"InternetGatewayDevice.ManagementServer.ConnectionRequestURL",
	} {
		assert.Contains(t, paths, kept)
	}
}

func TestSession_RefreshPrunesWholeTree(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskRefresh, nil)
	seedPaths(t, s, d.ID, "InternetGatewayDevice.LANDevice.1.Hosts.Host.3.HostName")
	cpe := newFakeCPE(t, newServer(t, s), true)

	assert.Equal(t, []string{"GetParameterNames", "GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, []string{
		"InternetGatewayDevice.DeviceInfo.UpTime",
		"InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID",
	}, storedPaths(t, s, d.ID))
}
