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
		igdWCD+"WANPPPConnection.2.Enable", "1",
		igdWCD+"WANPPPConnection.2.ConnectionType", "IP_Routed",
		igdWCD+"WANPPPConnection.2.NATEnabled", "1",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_VLANEnable", "1",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_8021P", "0",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_ServiceList", "INTERNET",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_LanInterface", "",
		igdWCD+"WANPPPConnection.2.X_ZTE-COM_IPMode", "IPv4",
		igdWCD+"WANPPPConnection.2.DNSEnabled", "1",
		igdWCD+"WANPPPConnection.2.DNSOverrideAllowed", "0",
		igdWCD+"WANPPPConnection.2.DNSServers", "",
		igdWCD+"WANPPPConnection.2.ConnectionTrigger", "AlwaysOn",
		igdWCD+"WANPPPConnection.2.MaxMRUSize", "1492",
		igdWCD+"WANIPConnection.1.Name", "omci_ipv4_dhcp_2",
		igdWCD+"WANIPConnection.1.ConnectionStatus", "Connected",
		igdWCD+"WANIPConnection.1.ExternalIPAddress", "10.12.0.50",
		igdWCD+"WANIPConnection.1.X_ZTE-COM_VLANID", "1012",
		igdWCD+"WANIPConnection.1.X_ZTE-COM_VLANEnable", "1",
		igdWCD+"WANIPConnection.1.X_ZTE-COM_ServiceList", "VoIP_TR069",
		igdWCD+"WANIPConnection.1.ConnectionType", "IP_Routed",
		igdWCD+"WANIPConnection.1.AddressingType", "DHCP",
		igdWCD+"WANIPConnection.1.Enable", "1",
		igdWCD+"WANIPConnection.1.MaxMTUSize", "1500",
		igdLAN+"LANEthernetInterfaceConfig.1.Enable", "1",
		igdLAN+"LANEthernetInterfaceConfig.2.Enable", "1",
		igdLAN+"LANEthernetInterfaceConfig.3.Enable", "1",
		igdLAN+"LANEthernetInterfaceConfig.4.Enable", "1",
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
	assert.True(t, ppp.Enabled)
	assert.Equal(t, "route", ppp.Mode)
	assert.Equal(t, "INTERNET", ppp.Service)
	assert.True(t, ppp.NAT)
	assert.True(t, ppp.VLANEnabled)
	assert.Equal(t, 1492, ppp.MTU)
	assert.Empty(t, ppp.Bind)
	assert.Empty(t, ppp.DNS)
	assert.False(t, ppp.TR069)

	ip := s.WAN[0]
	assert.Equal(t, "ip", ip.Kind)
	assert.True(t, ip.TR069)
	assert.Equal(t, "dhcp", ip.Addressing)
	assert.Equal(t, 1500, ip.MTU)
	assert.Equal(t, 4, s.LanPorts)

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

func TestSummarize_WANEditFields(t *testing.T) {
	ip := igdWCD + "WANIPConnection.3."
	s := SummarizeACS(acsParams(
		ip+"Name", "IPTV",
		ip+"ConnectionType", "PPPoE_Bridged",
		ip+"X_ZTE-COM_8021P", "5",
		ip+"X_ZTE-COM_LanInterface", "InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.2,InternetGatewayDevice.LANDevice.1.WLANConfiguration.3",
		ip+"AddressingType", "Static",
		ip+"SubnetMask", "255.255.255.0",
		ip+"DefaultGateway", "10.1.1.1",
		ip+"DNSServers", "8.8.8.8, 1.1.1.1",
		ip+"X_ZTE-COM_ServiceList", "OTHER",
	))
	require.Len(t, s.WAN, 1)
	w := s.WAN[0]
	assert.Equal(t, "bridge", w.Mode)
	assert.Equal(t, 5, w.Priority)
	assert.Equal(t, []string{"LAN2", "SSID3"}, w.Bind)
	assert.Equal(t, "static", w.Addressing)
	assert.Equal(t, "255.255.255.0", w.Mask)
	assert.Equal(t, "10.1.1.1", w.Gateway)
	assert.Equal(t, []string{"8.8.8.8", "1.1.1.1"}, w.DNS)
	assert.Equal(t, "OTHER", w.Service)
	assert.False(t, w.Enabled)
	assert.False(t, w.TR069)
	assert.Equal(t, 0, s.LanPorts)
}

func TestSummarize_ModeFromConnectionType(t *testing.T) {
	for conn, want := range map[string]string{"IP_Bridged": "bridge", "PPPoE_Bridged": "bridge", "IP_Routed": "route", "": "route"} {
		s := SummarizeACS(acsParams(igdWCD+"WANIPConnection.3.ConnectionType", conn))
		require.Len(t, s.WAN, 1)
		assert.Equal(t, want, s.WAN[0].Mode, conn)
	}
}

// Some firmwares name the management WAN instead of listing TR069 as a service.
func TestSummarize_TR069ByName(t *testing.T) {
	s := SummarizeACS(acsParams(igdWCD+"WANPPPConnection.1.Name", "1_tr069_R_VID_1012"))
	require.Len(t, s.WAN, 1)
	assert.True(t, s.WAN[0].TR069)
}
