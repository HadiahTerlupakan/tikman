# ACS: add, edit and delete WAN connections

## Intent

From an ACS device page, a technician or admin adds a second (custom) WAN
connection to a ZTE ONT, edits an existing one, or deletes one. Settings:
type (PPPoE or IPoE), mode (route or bridge), VLAN and 802.1p priority,
service list, NAT, PPPoE account or IPoE addressing (DHCP or static), LAN/SSID
port binding, MRU/MTU and DNS. The TR-069 management connection is never
edited or deleted, and no new connection may use its VLAN: losing it cuts
acsd off from the ONT.

Out of scope: IPv6 settings, non-ZTE vendors, TR-181 trees.

## What the ZTE F609/F670 trees show (2026-11-29 export)

- Every WAN object sits under one `WANDevice.1.WANConnectionDevice.1.`:
  `WANIPConnection.1` (TR069, DHCP, VLAN 1012, `omci_ipv4_dhcp_2`, created by
  the OLT over OMCI) and `WANPPPConnection.2` (Name `PPP`, VLAN 217).
  Instance numbers are shared between the IP and PPP tables.
- The `WANPPPConnection.` and `WANIPConnection.` object nodes are writable, so
  AddObject should be accepted. Unproven until tried on the POP ONT.
- Writable leaves used here, on both PPP and IP objects unless marked:
  `Enable`, `Name`, `ConnectionType` (`IP_Routed` | `PPPoE_Bridged`),
  `NATEnabled`, `X_ZTE-COM_VLANEnable`, `X_ZTE-COM_VLANID`,
  `X_ZTE-COM_8021P`, `X_ZTE-COM_ServiceList`, `X_ZTE-COM_LanInterface`,
  `X_ZTE-COM_IPMode` (always `IPv4`), `DNSEnabled`, `DNSOverrideAllowed`,
  `DNSServers`; PPP only: `Username`, `Password`, `ConnectionTrigger`
  (`AlwaysOn`), `MaxMRUSize`; IP only: `AddressingType` (`DHCP` | `Static`),
  `ExternalIPAddress`, `SubnetMask`, `DefaultGateway`, `MaxMTUSize`.
- Seen ServiceList values: `INTERNET`, `VoIP_TR069`. Offered for a custom
  connection: `INTERNET`, `VoIP`, `OTHER` (shortcut: the exact set ZTE
  accepts is unverified; widen after reading the ONT web UI's list).
- `X_ZTE-COM_LanInterface` is empty on every device seen. Assumed format:
  comma-separated object paths without a trailing dot, e.g.
  `InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.1,InternetGatewayDevice.LANDevice.1.WLANConfiguration.1`.
  Unverified; empty means "not bound".

## Contract

### acsd task payloads (internal/acs)

`add_object` gains optional `params`, the leaves to set on the new instance,
named relative to it:

```json
{"path": "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.",
 "params": [{"name": "Username", "value": "u", "type": "xsd:string"},
            {"name": "Password", "value": "<ciphertext>", "type": "xsd:string", "secret": true}]}
```

Session behaviour:
1. AddObject `path` → AddObjectResponse `InstanceNumber` N.
2. If `params` is non-empty: SetParameterValues with each name prefixed by
   `path + N + "."` (secret values decrypted as for `set`).
3. GetParameterValues `path + N + "."`, stored with SaveValues, so the page
   shows the new connection without a refresh.
4. If step 2 faults: DeleteObject `path + N + "."` in the same session (rollback,
   best effort), then the task fails with the SPV fault code and string.
   An AddObject fault fails the task as today.
5. Once the AddObject is sent, an add_object is never sent again: a session
   that ends before the answer, or an acsd restart (`RequeueSent`), fails the
   task with "AddObject terkirim tanpa jawaban; periksa daftar WAN di ONT
   sebelum menambah lagi". Only a fault answered to the AddObject itself
   follows the normal retry rules, since then nothing was made.

`delete_object` (existing, payload `{"path": "...WANPPPConnection.3."}`): on
DeleteObjectResponse, or a 9005 fault (the object is already gone, as on a
retried delete), delete the stored `acs_parameters` rows whose path starts
with `path`; the task is done.

`set` (existing) is used for edits.

### API (internal/api, internal/services)

All three routes: admin and technician only; device must be `active` (409
otherwise); JSON snake_case; 202 with `ACSActionResult {task, woken}`.

- `POST /api/v1/acs/devices/:id/wan` body `ACSWanSpec` → queues `add_object`.
- `PUT /api/v1/acs/devices/:id/wan` body `ACSWanSpec` plus `"path"` (the
  existing object path ending in `.`, as the summary names it) → queues `set`
  with only the leaves that differ from the stored values.
- `DELETE /api/v1/acs/devices/:id/wan?path=...` → queues `delete_object`.

```go
type ACSWanSpec struct {
	Path       string   `json:"path"`        // PUT only
	Type       string   `json:"type"`        // "pppoe" | "ipoe"; fixed on PUT (must match the object)
	Mode       string   `json:"mode"`        // "route" | "bridge"
	Name       string   `json:"name"`        // 1–64 printable
	Enabled    bool     `json:"enabled"`
	VLANID     int      `json:"vlan_id"`     // 0 = untagged, else 1–4094
	Priority   int      `json:"priority"`    // 0–7
	Service    string   `json:"service"`     // "INTERNET" | "VoIP" | "OTHER"
	NAT        bool     `json:"nat"`         // route only
	Username   string   `json:"username"`    // pppoe route: required on add
	Password   string   `json:"password"`    // pppoe route: required on add, empty on PUT = unchanged
	Addressing string   `json:"addressing"`  // ipoe route: "dhcp" | "static"
	IP         string   `json:"ip"`          // static: IPv4
	Mask       string   `json:"mask"`        // static: IPv4 netmask
	Gateway    string   `json:"gateway"`     // static: IPv4
	DNS        []string `json:"dns"`         // 0–2 IPv4; empty = from the server
	MTU        int      `json:"mtu"`         // 0 = default (1492 PPPoE, 1500 IPoE); else 576–1500
	Bind       []string `json:"bind"`        // subset of "LAN1".."LAN4", "SSID1".."SSID8" present on the device
}
```

Mapping to leaves (route PPPoE shown; bridge sets `ConnectionType`
`PPPoE_Bridged`, `NATEnabled` 0 and no account; IPoE uses the IP leaves):
`Enable`, `Name`, `ConnectionType`, `NATEnabled`, `X_ZTE-COM_VLANEnable`
(VLANID>0), `X_ZTE-COM_VLANID`, `X_ZTE-COM_8021P`, `X_ZTE-COM_ServiceList`,
`X_ZTE-COM_LanInterface`, `X_ZTE-COM_IPMode`=`IPv4`, `DNSEnabled`=1,
`DNSServers` (only when DNS given), `ConnectionTrigger`
`AlwaysOn` (PPP), `MaxMRUSize` / `MaxMTUSize`, `Username`, `Password`
(secret), `AddressingType`, `ExternalIPAddress`, `SubnetMask`,
`DefaultGateway`. Bridge mode always creates a `WANPPPConnection` (both object
types list `PPPoE_Bridged`; shortcut until verified on the ONT).
`DNSOverrideAllowed` is never written: TR-098's meaning is the opposite of
"use these servers" and ZTE's is unverified.

On edit only the leaves the form controls are sent, and only those that
differ from the stored tree: `ConnectionType`, `X_ZTE-COM_IPMode`,
`DNSEnabled` and `ConnectionTrigger` are add-time only, so a connection made
elsewhere (`IP_Bridged`, `IPv4&IPv6`, `OnDemand`) keeps them. Empty `dns` on
edit means unchanged. A tagged VLAN change sends `X_ZTE-COM_VLANID` together
with `X_ZTE-COM_VLANEnable`=1 (ZTE applies them as a pair); untagged sends
`X_ZTE-COM_VLANEnable`=0 only. Mode cannot change on edit.

Placement on add: the `WANConnectionDevice.N.` that holds a TR-069
connection (ZTE keeps every WAN there; an F670's two management WANs share it); object table `WANPPPConnection.` for
PPPoE and bridge, `WANIPConnection.` for IPoE.

Refusals (400, `ErrACSInvalidChange` with Indonesian text): invalid fields
above; a VLAN equal to any TR-069 connection's VLAN (an F670 has `TR069` on
VLAN 100 and `omci_ipv4_dhcp_2` on 1012); a Name containing `TR069`
(case-insensitive); a mode change on edit ("mode tidak bisa diubah; hapus lalu
tambah koneksi baru"); a bind target the device lacks. Refusals (422, `ErrACSTargetMissing`): PUT/DELETE path that is not one
of the device's WAN objects; no TR-069 connection found to place a new one.
PUT/DELETE of the TR-069 connection (ServiceList contains `TR069` or Name
contains `TR069`, case-insensitive) → 400.

Audit: `acs_add_wan`, `acs_update_wan`, `acs_delete_wan` on `acs_device`,
old/new values without passwords (`password_changed: true` instead).

### Summary (services.SummarizeACS)

`ACSWan` gains the fields the edit form needs, read from the stored tree:
`enabled`, `mode` (`bridge` when ConnectionType ends in `_Bridged`, else `route`), `service`,
`nat`, `priority`, `vlan_enabled`, `bind` (labels `LAN1`…, `SSID1`…),
`addressing`, `mask`, `gateway`, `dns` ([]string), `mtu`, and `tr069`
(true when ServiceList or Name contains TR069). `ACSSummary` gains
`lan_ports` (count of LANEthernetInterfaceConfig instances) so the form
offers only real ports; SSIDs come from `wifi`.

### Frontend

- WAN card: "Tambah koneksi" button (operators only).
- Each non-TR069 WAN: "Ubah" (full form) and "Hapus" (Popconfirm "Hapus
  koneksi <name>? Layanan di koneksi ini akan putus"). TR069 WAN: neither.
  The existing "Ubah PPPoE" button is replaced by "Ubah".
- One form modal for add and edit. Fields show or hide by type/mode/addressing;
  type and mode are fixed on edit. Bind is a checkbox group of
  LAN1..LAN{lan_ports} and the SSIDs. Client-side validation mirrors the
  server's: a PPPoE route needs a username on edit too, the name may not
  contain TR069, and the VLAN of every TR-069 WAN is refused. DNS starts empty
  on edit ("Kosongkan agar DNS tidak diubah", current DNS shown beside it) and
  empty sends `dns: []`, unchanged; on add, empty means DNS from the server.
- Success/queued/error toasts via `announceResult` / `announceError`.

## Verification before use

On the POP ONT (ZTEGC4B9435E), with the user's go: add a PPPoE route
connection on an unused VLAN, read it back, edit it, delete it. Confirms
AddObject, the ServiceList strings and the LanInterface format.
