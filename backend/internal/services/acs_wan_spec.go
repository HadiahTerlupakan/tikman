package services

import (
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ACSWanSpec is a WAN connection as the add and edit form sends it. Path
// names the object on edit; Type cannot change there.
type ACSWanSpec struct {
	Path       string   `json:"path"`
	Type       string   `json:"type"`
	Mode       string   `json:"mode"`
	Name       string   `json:"name"`
	Enabled    bool     `json:"enabled"`
	VLANID     int      `json:"vlan_id"`
	Priority   int      `json:"priority"`
	Service    string   `json:"service"`
	NAT        bool     `json:"nat"`
	Username   string   `json:"username"`
	Password   string   `json:"password"`
	Addressing string   `json:"addressing"`
	IP         string   `json:"ip"`
	Mask       string   `json:"mask"`
	Gateway    string   `json:"gateway"`
	DNS        []string `json:"dns"`
	MTU        int      `json:"mtu"`
	Bind       []string `json:"bind"`
}

// Limits from IEEE 802.1Q (priority 0–7; VLAN is maxVLANID) and RFC 791's 576-octet
// minimum datagram; 1492 leaves room for the 8-byte PPPoE header.
const (
	wanTypePPPoE      = "pppoe"
	wanTypeIPoE       = "ipoe"
	wanModeRoute      = "route"
	wanModeBridge     = "bridge"
	wanAddrDHCP       = "dhcp"
	wanAddrStatic     = "static"
	maxPriority8021P  = 7
	minWANMTU         = 576
	maxWANMTU         = 1500
	defaultPPPoEMRU   = 1492
	maxWANDNS         = 2
	maxLANPorts       = 4
	maxSSIDs          = 8
	xsdTypeUnsigned   = "xsd:unsignedInt"
	connTypeRouted    = "IP_Routed"
	connTypeBridged   = "PPPoE_Bridged"
	lanEthernetPrefix = "InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig."
	vlanEnableLeaf    = "X_ZTE-COM_VLANEnable"
	vlanIDLeaf        = "X_ZTE-COM_VLANID"
)

// wanServices is what a custom connection may carry. shortcut: the exact
// set ZTE accepts is unverified; widen after reading the ONT web UI's list.
var (
	wanServices = []string{"INTERNET", "VoIP", "OTHER"}
	wanBindRe   = regexp.MustCompile(`^(LAN|SSID)([1-9]\d*)$`)
)

func isIPv4(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is4()
}

func isNetmask(s string) bool {
	if !isIPv4(s) {
		return false
	}
	a := netip.MustParseAddr(s).As4()
	ones, bits := net.IPMask(a[:]).Size()
	return bits != 0 && ones > 0
}

func (w ACSWanSpec) validate(add bool) error {
	switch {
	case w.Type != wanTypePPPoE && w.Type != wanTypeIPoE:
		return invalid("tipe koneksi harus pppoe atau ipoe")
	case w.Mode != wanModeRoute && w.Mode != wanModeBridge:
		return invalid("mode harus route atau bridge")
	case w.Name == "" || len(w.Name) > maxPPPoEField || !printableASCII(w.Name, true):
		return invalid("nama koneksi harus 1–64 karakter biasa")
	case isTR069("", w.Name):
		return invalid("nama koneksi tidak boleh memuat TR069; nama itu menandai koneksi ACS")
	case w.VLANID < 0 || w.VLANID > maxVLANID:
		return invalid("VLAN harus 0 (tanpa tag) atau 1–4094")
	case w.Priority < 0 || w.Priority > maxPriority8021P:
		return invalid("prioritas 802.1p harus 0–7")
	case !slices.Contains(wanServices, w.Service):
		return invalid("layanan harus INTERNET, VoIP atau OTHER")
	case len(w.DNS) > maxWANDNS || slices.ContainsFunc(w.DNS, func(d string) bool { return !isIPv4(d) }):
		return invalid("DNS paling banyak 2 alamat IPv4")
	case w.MTU != 0 && (w.MTU < minWANMTU || w.MTU > maxWANMTU):
		return invalid("MTU harus 576–1500")
	}
	if w.Mode == wanModeBridge {
		return nil
	}
	if w.Type == wanTypePPPoE {
		return w.validateAccount(add)
	}
	return w.validateAddressing()
}

func (w ACSWanSpec) validateAccount(add bool) error {
	if w.Username == "" || len(w.Username) > maxPPPoEField || !printableASCII(w.Username, false) {
		return invalid("user PPPoE harus 1–64 karakter tanpa spasi")
	}
	if (add && w.Password == "") || len(w.Password) > maxPPPoEField || !printableASCII(w.Password, true) {
		return invalid("password PPPoE harus 1–64 karakter biasa")
	}
	return nil
}

func (w ACSWanSpec) validateAddressing() error {
	switch w.Addressing {
	case wanAddrDHCP:
		return nil
	case wanAddrStatic:
		if !isIPv4(w.IP) || !isNetmask(w.Mask) || !isIPv4(w.Gateway) {
			return invalid("IP statis butuh alamat, netmask dan gateway IPv4 yang valid")
		}
		return nil
	}
	return invalid("pengalamatan IPoE harus dhcp atau static")
}

// fitDevice checks the spec against what the device has: the TR-069 VLANs
// (an F670 has two management WANs), and the ports to bind. It returns the
// X_ZTE-COM_LanInterface value.
func (w ACSWanSpec) fitDevice(sum ACSSummary) (string, error) {
	vlan := strconv.Itoa(w.VLANID)
	if w.VLANID > 0 && slices.ContainsFunc(sum.WAN, func(c ACSWan) bool { return c.TR069 && c.VLAN == vlan }) {
		return "", invalid("VLAN " + vlan + " dipakai koneksi TR069; pakai VLAN lain")
	}
	paths := make([]string, 0, len(w.Bind))
	for _, label := range w.Bind {
		p := bindPath(sum, label)
		if p == "" {
			return "", invalid("port " + label + " tidak ada di ONT ini")
		}
		paths = append(paths, p)
	}
	return strings.Join(paths, ","), nil
}

// bindPath is the object path for a bind label, or "" if the device lacks it.
func bindPath(sum ACSSummary, label string) string {
	m := wanBindRe.FindStringSubmatch(label)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[2])
	if m[1] == "LAN" {
		if n > maxLANPorts || n > sum.LanPorts {
			return ""
		}
		return lanEthernetPrefix + m[2]
	}
	for _, wifi := range sum.WiFi {
		if wifi.Index == n && n <= maxSSIDs {
			return strings.TrimSuffix(wifi.Path, ".")
		}
	}
	return ""
}

func tr069WAN(sum ACSSummary) *ACSWan {
	for i := range sum.WAN {
		if sum.WAN[i].TR069 {
			return &sum.WAN[i]
		}
	}
	return nil
}

func wanStr(name, v string) acsSetParam {
	return acsSetParam{Name: name, Value: v, Type: xsdTypeString}
}
func wanBool(name string, v bool) acsSetParam {
	return acsSetParam{Name: name, Value: boolParam(v), Type: xsdTypeBoolean}
}
func wanUint(name string, v int) acsSetParam {
	return acsSetParam{Name: name, Value: strconv.Itoa(v), Type: xsdTypeUnsigned}
}

// leaves maps the spec to the object's leaves, named relative to it, without
// the password: that one is encrypted by the caller. DNSOverrideAllowed is
// never written: TR-098 gives it the opposite meaning of "use these servers",
// and ZTE's reading is unverified.
func (w ACSWanSpec) leaves(ppp bool, lanInterface string, add bool) []acsSetParam {
	routed := w.Mode == wanModeRoute
	ps := []acsSetParam{
		wanBool("Enable", w.Enabled), wanStr("Name", w.Name), wanBool("NATEnabled", w.NAT && routed),
		wanBool(vlanEnableLeaf, w.VLANID > 0), wanUint("X_ZTE-COM_8021P", w.Priority),
		wanStr("X_ZTE-COM_ServiceList", w.Service), wanStr("X_ZTE-COM_LanInterface", lanInterface),
	}
	if add {
		ps = append(ps, w.createLeaves(ppp)...)
	}
	if w.VLANID > 0 {
		ps = append(ps, wanUint(vlanIDLeaf, w.VLANID))
	}
	if len(w.DNS) > 0 {
		ps = append(ps, wanStr("DNSServers", strings.Join(w.DNS, ",")))
	}
	if ppp {
		ps = append(ps, wanUint("MaxMRUSize", w.mtu(defaultPPPoEMRU)))
		if routed {
			ps = append(ps, wanStr("Username", w.Username))
		}
		return ps
	}
	ps = append(ps, wanUint("MaxMTUSize", w.mtu(maxWANMTU)))
	if !routed {
		return ps
	}
	if w.Addressing == wanAddrDHCP {
		return append(ps, wanStr("AddressingType", "DHCP"))
	}
	return append(ps, wanStr("AddressingType", "Static"), wanStr("ExternalIPAddress", w.IP),
		wanStr("SubnetMask", w.Mask), wanStr("DefaultGateway", w.Gateway))
}

// createLeaves are set once, on add. The form does not show them, so an edit
// leaves a connection made elsewhere (IP_Bridged, IPv4&IPv6, OnDemand) as it is.
func (w ACSWanSpec) createLeaves(ppp bool) []acsSetParam {
	conn := connTypeRouted
	if w.Mode == wanModeBridge {
		conn = connTypeBridged
	}
	ps := []acsSetParam{wanStr("ConnectionType", conn), wanStr("X_ZTE-COM_IPMode", "IPv4"), wanBool("DNSEnabled", true)}
	if ppp {
		ps = append(ps, wanStr("ConnectionTrigger", "AlwaysOn"))
	}
	return ps
}

func (w ACSWanSpec) mtu(fallback int) int {
	if w.MTU == 0 {
		return fallback
	}
	return w.MTU
}
