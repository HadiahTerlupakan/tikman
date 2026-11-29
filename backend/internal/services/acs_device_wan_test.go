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

const (
	pppTable = igdWCD + "WANPPPConnection."
	ipTable  = igdWCD + "WANIPConnection."
	ppp2     = pppTable + "2."
)

type wanPayload struct {
	Path   string     `json:"path"`
	Params []setParam `json:"params"`
}

// wanTask returns the one queued task's path and params keyed by name.
func wanTask(t *testing.T, db *gorm.DB, id uuid.UUID, kind models.ACSTaskKind) (string, map[string]setParam) {
	t.Helper()
	tasks := acsTasks(t, db, id)
	require.Len(t, tasks, 1)
	require.Equal(t, kind, tasks[0].Kind)
	var p wanPayload
	require.NoError(t, json.Unmarshal(tasks[0].Payload, &p))
	out := map[string]setParam{}
	for _, sp := range p.Params {
		out[sp.Name] = sp
	}
	return p.Path, out
}

func requireSecret(t *testing.T, p setParam, plain string) {
	t.Helper()
	require.True(t, p.Secret)
	assert.Equal(t, "xsd:string", p.Type)
	got, err := utils.Decrypt(p.Value, acsTestKey)
	require.NoError(t, err)
	assert.Equal(t, plain, got)
}

func sp(name, value, typ string) setParam { return setParam{Name: name, Value: value, Type: typ} }

func strLeaf(name, value string) setParam  { return sp(name, value, "xsd:string") }
func boolLeaf(name, value string) setParam { return sp(name, value, "xsd:boolean") }
func uintLeaf(name, value string) setParam { return sp(name, value, "xsd:unsignedInt") }

func byName(ps ...setParam) map[string]setParam {
	out := map[string]setParam{}
	for _, p := range ps {
		out[p.Name] = p
	}
	return out
}

func pppoeRoute() ACSWanSpec {
	return ACSWanSpec{
		Type: "pppoe", Mode: "route", Name: "INTERNET2", Enabled: true, VLANID: 300, Priority: 1, Service: "INTERNET",
		NAT: true, Username: "pelanggan-002", Password: "rahasia-ppp", DNS: []string{"8.8.8.8"}, Bind: []string{"LAN2", "SSID1"},
	}
}

func commonLeaves(conn, nat, vlan, prio, service, bind string) []setParam {
	return []setParam{
		boolLeaf("Enable", "1"), strLeaf("ConnectionType", conn), boolLeaf("NATEnabled", nat), boolLeaf("X_ZTE-COM_VLANEnable", "1"),
		uintLeaf("X_ZTE-COM_VLANID", vlan), uintLeaf("X_ZTE-COM_8021P", prio), strLeaf("X_ZTE-COM_ServiceList", service),
		strLeaf("X_ZTE-COM_LanInterface", bind), strLeaf("X_ZTE-COM_IPMode", "IPv4"), boolLeaf("DNSEnabled", "1"),
	}
}

func TestAddWAN_PPPoERoute(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)

	res, err := svc.AddWAN(context.Background(), d.ID, pppoeRoute(), uuid.New())
	require.NoError(t, err)
	assert.True(t, res.Woken)
	assert.Equal(t, []uuid.UUID{d.ID}, w.ids)

	path, ps := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.Equal(t, pppTable, path)
	requireSecret(t, ps["Password"], "rahasia-ppp")
	delete(ps, "Password")
	want := append(commonLeaves("IP_Routed", "1", "300", "1", "INTERNET",
		"InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.2,InternetGatewayDevice.LANDevice.1.WLANConfiguration.1"),
		strLeaf("Name", "INTERNET2"), boolLeaf("DNSOverrideAllowed", "1"), strLeaf("DNSServers", "8.8.8.8"),
		strLeaf("ConnectionTrigger", "AlwaysOn"), uintLeaf("MaxMRUSize", "1492"), strLeaf("Username", "pelanggan-002"))
	assert.Equal(t, byName(want...), ps)

	task := acsTasks(t, db, d.ID)[0]
	assert.NotContains(t, string(task.Payload), "rahasia-ppp")
	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_add_wan", logs[0].Action)
	assert.Contains(t, string(logs[0].NewValue), "pelanggan-002")
	assert.Contains(t, string(logs[0].NewValue), `"password_changed":true`)
	assert.NotContains(t, string(logs[0].NewValue), "rahasia-ppp")
}

func TestAddWAN_Bridge(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ACSWanSpec{Type: "pppoe", Mode: "bridge", Name: "IPTV", Enabled: true, VLANID: 400, Service: "OTHER", NAT: true,
		Username: "ignored", Bind: []string{"LAN3"}}
	_, err := svc.AddWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)

	path, ps := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.Equal(t, pppTable, path)
	want := append(commonLeaves("PPPoE_Bridged", "0", "400", "0", "OTHER", "InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.3"),
		strLeaf("Name", "IPTV"), boolLeaf("DNSOverrideAllowed", "0"), strLeaf("ConnectionTrigger", "AlwaysOn"), uintLeaf("MaxMRUSize", "1492"))
	assert.Equal(t, byName(want...), ps)
}

func TestAddWAN_IPoEStatic(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ACSWanSpec{Type: "ipoe", Mode: "route", Name: "STATIC", Enabled: true, VLANID: 500, Priority: 7, Service: "INTERNET", NAT: true,
		Addressing: "static", IP: "203.0.113.10", Mask: "255.255.255.248", Gateway: "203.0.113.9", DNS: []string{"1.1.1.1", "8.8.4.4"}, MTU: 1400}
	_, err := svc.AddWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)

	path, ps := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.Equal(t, ipTable, path)
	want := append(commonLeaves("IP_Routed", "1", "500", "7", "INTERNET", ""),
		strLeaf("Name", "STATIC"), boolLeaf("DNSOverrideAllowed", "1"), strLeaf("DNSServers", "1.1.1.1,8.8.4.4"), uintLeaf("MaxMTUSize", "1400"),
		strLeaf("AddressingType", "Static"), strLeaf("ExternalIPAddress", "203.0.113.10"), strLeaf("SubnetMask", "255.255.255.248"),
		strLeaf("DefaultGateway", "203.0.113.9"))
	assert.Equal(t, byName(want...), ps)
}

func TestAddWAN_IPoEDHCPUntagged(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ACSWanSpec{Type: "ipoe", Mode: "route", Name: "DHCP", Service: "VoIP", Addressing: "dhcp"}
	_, err := svc.AddWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)

	path, ps := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.Equal(t, ipTable, path)
	want := byName(boolLeaf("Enable", "0"), strLeaf("Name", "DHCP"), strLeaf("ConnectionType", "IP_Routed"), boolLeaf("NATEnabled", "0"),
		boolLeaf("X_ZTE-COM_VLANEnable", "0"), uintLeaf("X_ZTE-COM_8021P", "0"), strLeaf("X_ZTE-COM_ServiceList", "VoIP"),
		strLeaf("X_ZTE-COM_LanInterface", ""), strLeaf("X_ZTE-COM_IPMode", "IPv4"), boolLeaf("DNSEnabled", "1"), boolLeaf("DNSOverrideAllowed", "0"),
		uintLeaf("MaxMTUSize", "1500"), strLeaf("AddressingType", "DHCP"))
	assert.Equal(t, want, ps)
}

// ppp2Spec is the stored WANPPPConnection.2 as the edit form would send it.
func ppp2Spec() ACSWanSpec {
	return ACSWanSpec{Path: ppp2, Type: "pppoe", Mode: "route", Name: "INTERNET_R_VID_217", Enabled: true, VLANID: 217,
		Service: "INTERNET", NAT: true, Username: "pelanggan-001"}
}

func TestUpdateWAN_OnlyChangedLeaf(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ppp2Spec()
	spec.VLANID = 218
	_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)

	_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
	assert.Equal(t, byName(uintLeaf(ppp2+"X_ZTE-COM_VLANID", "218")), ps)
	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_update_wan", logs[0].Action)
	assert.Contains(t, string(logs[0].OldValue), `"vlan":"217"`)
	assert.Contains(t, string(logs[0].NewValue), `"vlan_id":218`)
}

func TestUpdateWAN_PasswordOnlyWhenGiven(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ppp2Spec()
	spec.Password = "rahasia-baru"
	_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)

	_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
	require.Len(t, ps, 1)
	requireSecret(t, ps[ppp2+"Password"], "rahasia-baru")
	assert.NotContains(t, string(acsTasks(t, db, d.ID)[0].Payload), "rahasia-baru")
	assert.NotContains(t, string(acsAudits(t, db)[0].NewValue), "rahasia-baru")
}

func TestUpdateWAN_NothingChangedRefused(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	_, err := svc.UpdateWAN(context.Background(), d.ID, ppp2Spec(), uuid.New())
	assert.ErrorIs(t, err, ErrACSInvalidChange)
	assert.Empty(t, acsTasks(t, db, d.ID))
}

func TestDeleteWAN_QueuesDeleteObject(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	_, err := svc.DeleteWAN(context.Background(), d.ID, ppp2, uuid.New())
	require.NoError(t, err)

	path, ps := wanTask(t, db, d.ID, models.ACSTaskDeleteObject)
	assert.Equal(t, ppp2, path)
	assert.Empty(t, ps)
	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_delete_wan", logs[0].Action)
	assert.Contains(t, string(logs[0].OldValue), "INTERNET_R_VID_217")
}

func TestAddWAN_Validation(t *testing.T) {
	for name, mutate := range map[string]func(*ACSWanSpec){
		"type":                func(s *ACSWanSpec) { s.Type = "dsl" },
		"mode":                func(s *ACSWanSpec) { s.Mode = "nat" },
		"empty name":          func(s *ACSWanSpec) { s.Name = "" },
		"long name":           func(s *ACSWanSpec) { s.Name = strings.Repeat("n", 65) },
		"vlan 4095":           func(s *ACSWanSpec) { s.VLANID = 4095 },
		"vlan negative":       func(s *ACSWanSpec) { s.VLANID = -1 },
		"tr069 vlan":          func(s *ACSWanSpec) { s.VLANID = 1012 },
		"priority 8":          func(s *ACSWanSpec) { s.Priority = 8 },
		"service":             func(s *ACSWanSpec) { s.Service = "IPTV" },
		"no username":         func(s *ACSWanSpec) { s.Username = "" },
		"username space":      func(s *ACSWanSpec) { s.Username = "a b" },
		"no password":         func(s *ACSWanSpec) { s.Password = "" },
		"long password":       func(s *ACSWanSpec) { s.Password = strings.Repeat("p", 65) },
		"three dns":           func(s *ACSWanSpec) { s.DNS = []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"} },
		"bad dns":             func(s *ACSWanSpec) { s.DNS = []string{"dns.google"} },
		"mtu 575":             func(s *ACSWanSpec) { s.MTU = 575 },
		"mtu 1501":            func(s *ACSWanSpec) { s.MTU = 1501 },
		"bind unknown label":  func(s *ACSWanSpec) { s.Bind = []string{"WAN1"} },
		"bind missing port":   func(s *ACSWanSpec) { s.Bind = []string{"LAN5"} },
		"bind missing ssid":   func(s *ACSWanSpec) { s.Bind = []string{"SSID3"} },
		"ipoe no addressing":  func(s *ACSWanSpec) { s.Type, s.Addressing = "ipoe", "" },
		"static bad ip":       func(s *ACSWanSpec) { *s = staticSpec(); s.IP = "203.0.113" },
		"static bad mask":     func(s *ACSWanSpec) { *s = staticSpec(); s.Mask = "255.0.255.0" },
		"static no gateway":   func(s *ACSWanSpec) { *s = staticSpec(); s.Gateway = "" },
		"static ipv6 address": func(s *ACSWanSpec) { *s = staticSpec(); s.IP = "2001:db8::1" },
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, w := newACSTestService(t)
			d := seedF609(t, db, models.ACSStateActive)
			spec := pppoeRoute()
			mutate(&spec)
			_, err := svc.AddWAN(context.Background(), d.ID, spec, uuid.New())
			assert.ErrorIs(t, err, ErrACSInvalidChange)
			assert.Empty(t, acsTasks(t, db, d.ID))
			assert.Empty(t, w.ids)
		})
	}
}

func staticSpec() ACSWanSpec {
	return ACSWanSpec{Type: "ipoe", Mode: "route", Name: "STATIC", Service: "INTERNET", Addressing: "static",
		IP: "203.0.113.10", Mask: "255.255.255.0", Gateway: "203.0.113.1"}
}

func TestAddWAN_NoTR069ConnectionToPlaceItBeside(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000042", time.Minute, models.ACSStateActive)
	seedACSParams(t, db, d.ID, acsParams(ppp2+"Name", "PPP", igdLAN+"LANEthernetInterfaceConfig.2.Enable", "1"))
	_, err := svc.AddWAN(context.Background(), d.ID, pppoeRoute(), uuid.New())
	assert.ErrorIs(t, err, ErrACSTargetMissing)
}

func TestUpdateWAN_Refusals(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*ACSWanSpec)
		want   error
	}{
		"empty path":    {func(s *ACSWanSpec) { s.Path = "" }, ErrACSTargetMissing},
		"unknown path":  {func(s *ACSWanSpec) { s.Path = pppTable + "9." }, ErrACSTargetMissing},
		"wifi path":     {func(s *ACSWanSpec) { s.Path = igdLAN + "WLANConfiguration.1." }, ErrACSTargetMissing},
		"tr069":         {func(s *ACSWanSpec) { s.Path, s.Type, s.Addressing = ipTable+"1.", "ipoe", "dhcp" }, ErrACSInvalidChange},
		"type change":   {func(s *ACSWanSpec) { s.Type, s.Addressing = "ipoe", "dhcp" }, ErrACSInvalidChange},
		"tr069 vlan":    {func(s *ACSWanSpec) { s.VLANID = 1012 }, ErrACSInvalidChange},
		"invalid field": {func(s *ACSWanSpec) { s.Priority = 9 }, ErrACSInvalidChange},
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedF609(t, db, models.ACSStateActive)
			spec := ppp2Spec()
			c.mutate(&spec)
			_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
			assert.ErrorIs(t, err, c.want)
			assert.Empty(t, acsTasks(t, db, d.ID))
		})
	}
}

func TestDeleteWAN_Refusals(t *testing.T) {
	for path, want := range map[string]error{
		"":              ErrACSTargetMissing,
		pppTable + "9.": ErrACSTargetMissing,
		igdWCD:          ErrACSTargetMissing,
		ipTable + "1.":  ErrACSInvalidChange,
	} {
		svc, db, _ := newACSTestService(t)
		d := seedF609(t, db, models.ACSStateActive)
		_, err := svc.DeleteWAN(context.Background(), d.ID, path, uuid.New())
		assert.ErrorIs(t, err, want, path)
		assert.Empty(t, acsTasks(t, db, d.ID))
	}
}

func TestWAN_QuarantinedRefused(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateQuarantined)
	_, err := svc.AddWAN(context.Background(), d.ID, pppoeRoute(), uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	spec := ppp2Spec()
	spec.VLANID = 218
	_, err = svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	_, err = svc.DeleteWAN(context.Background(), d.ID, ppp2, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	assert.Empty(t, acsTasks(t, db, d.ID))
	assert.Empty(t, w.ids)
}
