package services

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tikman/olt-provisioning/internal/models"
)

// ACSSummary is what the ACS pages show of a stored TR-098 parameter tree.
type ACSSummary struct {
	UptimeSeconds *int64      `json:"uptime_seconds,omitempty"`
	WAN           []ACSWan    `json:"wan"`
	WiFi          []ACSWifi   `json:"wifi"`
	Hosts         []ACSHost   `json:"hosts"`
	Optical       *ACSOptical `json:"optical,omitempty"`
	// LanPorts counts LANEthernetInterfaceConfig instances, the ports a WAN can bind.
	LanPorts int `json:"lan_ports"`
}

// ACSWan is one WAN connection; Kind is "ppp" or "ip".
type ACSWan struct {
	Path          string `json:"path"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	IP            string `json:"ip"`
	Username      string `json:"username"`
	VLAN          string `json:"vlan"`
	UptimeSeconds *int64 `json:"uptime_seconds,omitempty"`
	Enabled       bool   `json:"enabled"`
	// Mode is "route" or "bridge", from ConnectionType.
	Mode        string `json:"mode"`
	Service     string `json:"service"`
	NAT         bool   `json:"nat"`
	Priority    int    `json:"priority"`
	VLANEnabled bool   `json:"vlan_enabled"`
	// Bind labels the ports in X_ZTE-COM_LanInterface: "LAN1".., "SSID1"...
	Bind []string `json:"bind"`
	// Addressing is "dhcp" or "static" on IP connections, empty on PPP.
	Addressing string   `json:"addressing"`
	Mask       string   `json:"mask"`
	Gateway    string   `json:"gateway"`
	DNS        []string `json:"dns"`
	// MTU is MaxMRUSize on PPP connections, MaxMTUSize on IP ones.
	MTU int `json:"mtu"`
	// TR069 marks the management connection acsd reaches the CPE through.
	TR069 bool `json:"tr069"`
}

// ACSWifi is one WLANConfiguration instance.
type ACSWifi struct {
	Index int    `json:"index"`
	Path  string `json:"path"`
	SSID  string `json:"ssid"`
	// Security is the BeaconType: "Basic" is open or WEP, the rest WPA.
	Security string `json:"security"`
	Band     string `json:"band"`
	Status   string `json:"status"`
	Channel  string `json:"channel"`
	Enabled  bool   `json:"enabled"`
	Clients  int    `json:"clients"`
}

// ACSHost is one LAN host the CPE knows of.
type ACSHost struct {
	HostName  string `json:"host_name"`
	IP        string `json:"ip"`
	Interface string `json:"interface"`
	Active    bool   `json:"active"`
}

// ACSOptical is the PON transceiver's readings.
type ACSOptical struct {
	RxDBm        *float64 `json:"rx_dbm,omitempty"`
	TxDBm        *float64 `json:"tx_dbm,omitempty"`
	TemperatureC *float64 `json:"temperature_c,omitempty"`
	VoltageV     *float64 `json:"voltage_v,omitempty"`
}

var (
	acsWanRe  = regexp.MustCompile(`^WANDevice\.(\d+)\.WANConnectionDevice\.(\d+)\.WAN(PPP|IP)Connection\.(\d+)\.([^.]+)$`)
	acsWifiRe = regexp.MustCompile(`^LANDevice\.\d+\.WLANConfiguration\.(\d+)\.([^.]+)$`)
	acsHostRe = regexp.MustCompile(`^LANDevice\.\d+\.Hosts\.Host\.(\d+)\.([^.]+)$`)
	acsPONRe  = regexp.MustCompile(`^WANDevice\.(\d+)\.X_ZTE-COM_WANPONInterfaceConfig\.([^.]+)$`)
	acsLANRe  = regexp.MustCompile(`^LANDevice\.\d+\.LANEthernetInterfaceConfig\.(\d+)\.[^.]+$`)
	acsBindRe = regexp.MustCompile(`\.(LANEthernetInterfaceConfig|WLANConfiguration)\.(\d+)\.?$`)
)

const acsRootTR098 = "InternetGatewayDevice."

// acsFields is one instance's leaf values, keyed by the instance numbers
// that name it so instances sort in the CPE's own order.
type acsFields struct {
	order  []int
	path   string
	values map[string]string
}

type acsGroup map[string]*acsFields

// set records one leaf; path is the full parameter path it came from.
func (g acsGroup) set(key string, order []int, path, leaf, value string) {
	f, ok := g[key]
	if !ok {
		f = &acsFields{order: order, path: strings.TrimSuffix(path, leaf), values: map[string]string{}}
		g[key] = f
	}
	f.values[leaf] = value
}

func (g acsGroup) sorted() []*acsFields {
	out := make([]*acsFields, 0, len(g))
	for _, f := range g {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return lessInts(out[i].order, out[j].order) })
	return out
}

func lessInts(a, b []int) bool {
	for i := range a {
		if i >= len(b) || a[i] != b[i] {
			return i < len(b) && a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

func atois(ss ...string) []int {
	out := make([]int, len(ss))
	for i, s := range ss {
		out[i], _ = strconv.Atoi(s)
	}
	return out
}

// SummarizeACS picks the fields the ACS pages show out of a TR-098 tree. A
// tree it does not recognise (TR-181, another vendor) gives an empty summary.
func SummarizeACS(params []models.ACSParameter) ACSSummary {
	wan, wifi, hosts, pon := acsGroup{}, acsGroup{}, acsGroup{}, acsGroup{}
	lanPorts := map[string]bool{}
	var s ACSSummary
	for _, p := range params {
		path, ok := strings.CutPrefix(p.Path, acsRootTR098)
		if !ok {
			continue
		}
		if path == "DeviceInfo.UpTime" {
			s.UptimeSeconds = parseInt64(p.Value)
		} else if m := acsWanRe.FindStringSubmatch(path); m != nil {
			wan.set(m[1]+"."+m[2]+"."+m[3]+"."+m[4], append(atois(m[1], m[2]), kindOrder(m[3]), atois(m[4])[0]), p.Path, m[5], p.Value)
		} else if m := acsWifiRe.FindStringSubmatch(path); m != nil {
			wifi.set(m[1], atois(m[1]), p.Path, m[2], p.Value)
		} else if m := acsHostRe.FindStringSubmatch(path); m != nil {
			hosts.set(m[1], atois(m[1]), p.Path, m[2], p.Value)
		} else if m := acsPONRe.FindStringSubmatch(path); m != nil {
			pon.set(m[1], atois(m[1]), p.Path, m[2], p.Value)
		} else if m := acsLANRe.FindStringSubmatch(path); m != nil {
			lanPorts[m[1]] = true
		}
	}
	s.LanPorts = len(lanPorts)
	s.WAN, s.WiFi, s.Hosts = summarizeWAN(wan), summarizeWifi(wifi), summarizeHosts(hosts)
	s.Optical = summarizeOptical(pon)
	return s
}

// kindOrder sorts IP connections before PPP within one connection device.
func kindOrder(kind string) int {
	if kind == "PPP" {
		return 1
	}
	return 0
}

func summarizeWAN(g acsGroup) []ACSWan {
	out := []ACSWan{}
	for _, f := range g.sorted() {
		kind := "ip"
		if f.order[2] == 1 {
			kind = "ppp"
		}
		out = append(out, wanFields(f.path, kind, f.values))
	}
	return out
}

func wanFields(path, kind string, v map[string]string) ACSWan {
	w := ACSWan{
		Path: path, Name: v["Name"], Kind: kind, Status: v["ConnectionStatus"], IP: v["ExternalIPAddress"],
		Username: v["Username"], VLAN: v["X_ZTE-COM_VLANID"], UptimeSeconds: parseInt64(v["Uptime"]),
		Enabled: isTrue(v["Enable"]), Mode: "route", Service: v["X_ZTE-COM_ServiceList"], NAT: isTrue(v["NATEnabled"]),
		VLANEnabled: isTrue(v["X_ZTE-COM_VLANEnable"]), Bind: bindLabels(v["X_ZTE-COM_LanInterface"]),
		Addressing: strings.ToLower(v["AddressingType"]), Mask: v["SubnetMask"], Gateway: v["DefaultGateway"],
		DNS: splitList(v["DNSServers"]), MTU: atois(v["MaxMTUSize"])[0],
		Priority: atois(v["X_ZTE-COM_8021P"])[0], TR069: isTR069(v["X_ZTE-COM_ServiceList"], v["Name"]),
	}
	if strings.HasSuffix(v["ConnectionType"], "_Bridged") {
		w.Mode = "bridge"
	}
	if kind == "ppp" {
		w.MTU = atois(v["MaxMRUSize"])[0]
	}
	return w
}

func isTR069(service, name string) bool {
	return strings.Contains(strings.ToUpper(service), "TR069") || strings.Contains(strings.ToUpper(name), "TR069")
}

// bindLabels turns the LanInterface path list into the labels the form shows.
func bindLabels(raw string) []string {
	out := []string{}
	for _, p := range splitList(raw) {
		m := acsBindRe.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		label := "LAN"
		if m[1] == "WLANConfiguration" {
			label = "SSID"
		}
		out = append(out, label+m[2])
	}
	return out
}

func splitList(raw string) []string {
	out := []string{}
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func summarizeWifi(g acsGroup) []ACSWifi {
	out := []ACSWifi{}
	for _, f := range g.sorted() {
		v := f.values
		clients, _ := strconv.Atoi(v["TotalAssociations"])
		out = append(out, ACSWifi{
			Index: f.order[0], Path: f.path, SSID: v["SSID"], Security: v["BeaconType"], Band: v["X_ZTE-COM_RFBand"], Status: v["Status"],
			Channel: v["Channel"], Enabled: isTrue(v["Enable"]), Clients: clients,
		})
	}
	return out
}

func summarizeHosts(g acsGroup) []ACSHost {
	out := []ACSHost{}
	for _, f := range g.sorted() {
		v := f.values
		out = append(out, ACSHost{HostName: v["HostName"], IP: v["IPAddress"], Interface: v["InterfaceType"], Active: isTrue(v["Active"])})
	}
	return out
}

// summarizeOptical reads the first PON interface. ZTE reports raw SFF-8472
// units: power in 0.1 µW, temperature in 1/256 °C, voltage in 100 µV.
// The units were inferred from the stored values; check them against the OLT.
func summarizeOptical(g acsGroup) *ACSOptical {
	all := g.sorted()
	if len(all) == 0 {
		return nil
	}
	v := all[0].values
	return &ACSOptical{
		RxDBm:        rawPowerDBm(v["RXPower"]),
		TxDBm:        rawPowerDBm(v["TXPower"]),
		TemperatureC: scaled(v["TransceiverTemperature"], 1.0/256),
		VoltageV:     scaled(v["SupplyVoltage"], 1e-4),
	}
}

// rawPowerDBm converts 0.1 µW units to dBm; 0 means no light, not -inf.
func rawPowerDBm(raw string) *float64 {
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n <= 0 {
		return nil
	}
	dbm := math.Round(10*math.Log10(n*0.1/1000)*100) / 100
	return &dbm
}

func scaled(raw string, factor float64) *float64 {
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	v := n * factor
	return &v
}

func parseInt64(raw string) *int64 {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func isTrue(v string) bool { return v == "1" || strings.EqualFold(v, "true") }
