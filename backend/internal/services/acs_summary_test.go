package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

func acsParams(kv ...string) []models.ACSParameter {
	out := make([]models.ACSParameter, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, models.ACSParameter{Path: kv[i], Value: kv[i+1]})
	}
	return out
}

const (
	igdWCD = "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1."
	igdLAN = "InternetGatewayDevice.LANDevice.1."
	igdPON = "InternetGatewayDevice.WANDevice.1.X_ZTE-COM_WANPONInterfaceConfig."
)

func zteF609Params() []models.ACSParameter {
	return acsParams(
		"InternetGatewayDevice.DeviceInfo.UpTime", "1216",
		igdWCD+"WANPPPConnection.2.Name", "INTERNET_R_VID_217",
		igdWCD+"WANPPPConnection.2.Username", "pelanggan-001",
		igdWCD+"WANPPPConnection.2.ConnectionStatus", "Connected",
		igdWCD+"WANPPPConnection.2.ExternalIPAddress", "10.10.9.9",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_VLANID", "217",
		igdWCD+"WANPPPConnection.2.Uptime", "600",
		igdWCD+"WANIPConnection.1.Name", "omci_ipv4_dhcp_2",
		igdWCD+"WANIPConnection.1.ConnectionStatus", "Connected",
		igdWCD+"WANIPConnection.1.ExternalIPAddress", "10.12.0.50",
		igdWCD+"WANIPConnection.1.X_ZTE-COM_VLANID", "1012",
		igdLAN+"WLANConfiguration.2.SSID", "Contoh-WiFi-2",
		igdLAN+"WLANConfiguration.2.Enable", "0",
		igdLAN+"WLANConfiguration.1.SSID", "Contoh-WiFi",
		igdLAN+"WLANConfiguration.1.Enable", "1",
		igdLAN+"WLANConfiguration.1.Status", "Up",
		igdLAN+"WLANConfiguration.1.Channel", "7",
		igdLAN+"WLANConfiguration.1.X_ZTE-COM_RFBand", "2.4GHz",
		igdLAN+"WLANConfiguration.1.TotalAssociations", "4",
		igdLAN+"WLANConfiguration.1.BeaconType", "WPAand11i",
		igdLAN+"Hosts.Host.1.HostName", "laptop-a",
		igdLAN+"Hosts.Host.1.IPAddress", "192.168.1.2",
		igdLAN+"Hosts.Host.1.InterfaceType", "802.11",
		igdLAN+"Hosts.Host.1.Active", "1",
		igdLAN+"Hosts.Host.2.HostName", "hp-b",
		igdLAN+"Hosts.Host.2.IPAddress", "192.168.1.3",
		igdLAN+"Hosts.Host.2.InterfaceType", "802.11",
		igdLAN+"Hosts.Host.2.Active", "1",
		igdPON+"RXPower", "92",
		igdPON+"TXPower", "17407",
		igdPON+"TransceiverTemperature", "10351",
		igdPON+"SupplyVoltage", "32440",
	)
}

func TestSummarize_ZTEF609(t *testing.T) {
	s := SummarizeACS(zteF609Params())

	require.NotNil(t, s.UptimeSeconds)
	assert.Equal(t, int64(1216), *s.UptimeSeconds)

	require.Len(t, s.WAN, 2)
	var ppp *ACSWan
	for i := range s.WAN {
		if s.WAN[i].Kind == "ppp" {
			ppp = &s.WAN[i]
		}
	}
	require.NotNil(t, ppp)
	assert.Equal(t, "INTERNET_R_VID_217", ppp.Name)
	assert.Equal(t, "pelanggan-001", ppp.Username)
	assert.Equal(t, "Connected", ppp.Status)
	assert.Equal(t, "10.10.9.9", ppp.IP)
	assert.Equal(t, "217", ppp.VLAN)
	assert.Equal(t, igdWCD+"WANPPPConnection.2.", ppp.Path)
	require.NotNil(t, ppp.UptimeSeconds)
	assert.Equal(t, int64(600), *ppp.UptimeSeconds)

	require.Len(t, s.WiFi, 2)
	assert.Equal(t, 1, s.WiFi[0].Index)
	assert.Equal(t, "Contoh-WiFi", s.WiFi[0].SSID)
	assert.True(t, s.WiFi[0].Enabled)
	assert.Equal(t, "Up", s.WiFi[0].Status)
	assert.Equal(t, "7", s.WiFi[0].Channel)
	assert.Equal(t, "2.4GHz", s.WiFi[0].Band)
	assert.Equal(t, 4, s.WiFi[0].Clients)
	assert.Equal(t, igdLAN+"WLANConfiguration.1.", s.WiFi[0].Path)
	assert.Equal(t, "WPAand11i", s.WiFi[0].Security)
	assert.Equal(t, 2, s.WiFi[1].Index)
	assert.False(t, s.WiFi[1].Enabled)

	require.Len(t, s.Hosts, 2)
	assert.Equal(t, "laptop-a", s.Hosts[0].HostName)
	assert.Equal(t, "192.168.1.2", s.Hosts[0].IP)
	assert.Equal(t, "802.11", s.Hosts[0].Interface)
	assert.True(t, s.Hosts[0].Active)

	require.NotNil(t, s.Optical)
	require.NotNil(t, s.Optical.RxDBm)
	assert.InDelta(t, -20.4, *s.Optical.RxDBm, 0.05)
	assert.InDelta(t, 2.4, *s.Optical.TxDBm, 0.05)
	assert.InDelta(t, 40.4, *s.Optical.TemperatureC, 0.05)
	assert.InDelta(t, 3.244, *s.Optical.VoltageV, 0.05)
}

func TestSummarize_UnknownVendorIsEmpty(t *testing.T) {
	s := SummarizeACS(acsParams("Device.DeviceInfo.UpTime", "50"))
	assert.Empty(t, s.WAN)
	assert.Empty(t, s.WiFi)
	assert.Empty(t, s.Hosts)
	assert.Nil(t, s.Optical)
}

func TestSummarize_RxPowerZeroIsNoSignal(t *testing.T) {
	s := SummarizeACS(acsParams(igdPON+"RXPower", "0", igdPON+"TXPower", "17407"))
	require.NotNil(t, s.Optical)
	assert.Nil(t, s.Optical.RxDBm)
	assert.NotNil(t, s.Optical.TxDBm)
}
