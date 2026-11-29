# Native ACS (TR-069) in TikMan

## Intent

The ONTs are managed over TR-069 by a trial GenieACS install. The user wants
no GenieACS at all: TikMan gets its own ACS, written in Go, inside this repo,
so one screen shows an ONT's OLT side (optical, status) and its CPE side (WAN,
PPPoE, WiFi), every change goes through TikMan's login, roles and audit log,
and the ACS is locked down by design.

The GenieACS install is a trial only, so there is no migration: ONTs are
pointed at the new ACS (new URL, new non-standard port) and GenieACS is
removed.

Fleet today (Cariu C300 alone): ~700 ONUs — ZTE (ZTEG ~580), ZICG ~50,
RTEG ~40, GGCL ~20 — plus HSGQ OLT sites. Both TR-098
(`InternetGatewayDevice.`) and TR-181 (`Device.`) data models are in the field.

## Goals

Delivered in phases, each usable on its own.

1. **MVP engine (`cmd/acsd`).**
   - CWMP endpoint: Inform, GetParameterNames, GetParameterValues,
     SetParameterValues, AddObject, DeleteObject, Reboot, FactoryReset,
     TransferComplete, Fault handling.
   - Device registry, stored parameter tree, task queue, Connection Request
     ("summon").
   - Per-device CWMP and Connection Request credentials; unknown devices
     quarantined.
   - Tested against 1–2 test ONTs per vendor.
2. **UI and API in TikMan.**
   - ACS device list (only the shown columns are read from the DB).
   - An "ACS" tab on the existing ONT page: WAN/PPPoE status, IP, WiFi,
     LAN hosts, uptime, firmware, last inform, pending tasks, faults.
   - Actions: refresh, summon, reboot, set WiFi, set PPPoE; factory reset
     admin-only.
   - Every write is an audit log entry.
3. **Provisioning per vendor.**
   - Vendor profiles (ZTE first, then GGCL, RTEG, ZICG, HSGQ): logical
     fields (PPPoE user, WAN IP, SSID, RX power…) mapped to paths.
   - On BOOTSTRAP: set periodic inform, credentials, and the service config
     TikMan already holds for that ONT (PPPoE user + encrypted password).
   - Never re-provision a device whose config already matches.
4. **Cutover.** Point the fleet at acsd per OLT; remove GenieACS.

## Non-goals

- Firmware upgrade (`Download`) — later, needs a file server.
- STUN/UDP Connection Request (ONTs are routable from the ACS).
- A GenieACS-compatible API or provision scripts.

## Architecture

```
ONT ──CWMP (HTTP/HTTPS, port ACS_CWMP_PORT)──▶ acsd ──▶ Postgres (acs_*)
                                                 ▲  ▲
            Connection Request (HTTP digest) ────┘  │ Redis "acs:wake"
TikMan api (RBAC, audit) ── writes acs_tasks ───────┘
```

- `cmd/acsd` is its own binary and container (like `flowd`, `trapd`), built
  from `Dockerfile.worker`. It shares Postgres and Redis with `api`.
- `api` never talks CWMP. It inserts `acs_tasks` and publishes the device id
  on Redis `acs:wake`; acsd sends the Connection Request. The next session
  drains the queue.
- Deployed next to TikMan (radpro, 113.192.0.4). The CWMP port is published
  on the host and the host firewall allows it only from ONT management
  ranges. Later, a local TR-069 VLAN takes over the same role and the public
  listener goes away.
- Port is set by `ACS_CWMP_PORT`, non-standard (not 7547). That only cuts
  scanner noise; the security comes from the items below.

## CWMP session

- One HTTP POST per SOAP envelope. Session key: a `Set-Cookie` session id
  issued on the InformResponse; for CPEs that drop cookies, fall back to the
  TCP connection.
- Flow: Inform → InformResponse; empty POST → next queued RPC, one at a
  time; responses update state; queue empty → `204 No Content`.
- Limits: body 4 MB, session 60 s idle, 200 RPCs per session, one session
  per device at a time.
- Accept CWMP namespaces 1.0–1.4; reply with the namespace the CPE used.
- `HoldRequests`, `NoMoreRequests` and `cwmp:ID` echoed as the CPE sent them.
- Faults: CWMP fault code and string stored on the task; 9005 (invalid
  parameter name) and 9002 do not retry; other faults retry up to 3 times,
  then the task is `failed` and surfaces on the device.

### Inform handling

- DeviceId (Manufacturer, OUI, ProductClass, SerialNumber) identifies the
  device; `acs_devices` key = `oui-productclass-serial`.
- Events: `0 BOOTSTRAP` → full discovery and provisioning;
  `1 BOOT` → refresh summary;
  `6 CONNECTION REQUEST` → drain queue;
  `7 TRANSFER COMPLETE`, `M Reboot` → close tasks.
- Inform parameters are stored. A full GetParameterNames walk runs only on
  BOOTSTRAP, on demand, or when a profile path is missing — never on every
  periodic inform. Periodic informs fetch only the vendor profile's
  summary set.

## Data model (migrations `85_acs_*.sql`)

- `acs_devices`
  - Identity: id uuid, device_key unique, oui, product_class,
    serial_number, manufacturer, data_model (`tr098`/`tr181`),
    software_version.
  - Session: last_inform_at, last_boot_at, remote_ip.
  - `ont_id` → `onts.id` nullable.
  - `state`: `quarantined` | `active` | `disabled`.
  - CWMP credentials: cwmp_username, cwmp_password_enc.
  - Connection Request: cr_url, cr_username, cr_password_enc.
- `acs_parameters` — PK (device_id, path); value text, type, writable,
  updated_at. ~700 devices × a few thousand paths is a few million rows.
- `acs_tasks`
  - Identity: id, device_id, kind, payload jsonb.
  - `status`: `queued` | `sent` | `done` | `failed` | `expired`.
  - attempts, fault_code, fault_string.
  - created_by (user id), created_at, done_at.
  - Expire after 24 h.
- `acs_events` — inform history (device_id, events, at), 30 days.

## Linking to `onts`

Match on serial: OLT shows e.g. `ZTEGC1234567`, TR-069 may report
`ZTEGC1234567`, hex (`5A544547…`) or only the 8-digit part. A per-vendor
normaliser maps both to one form. A device that does not match stays
unlinked but usable, and is listed under "Belum terhubung ke ONT".

## Security

1. **Network.** CWMP port reachable only from ONT ranges (host firewall). UI
   and API are as today (Cloudflare tunnel + login).
2. **CPE → ACS auth.** HTTP Digest per device.
   - A shared *bootstrap* credential is set in the OLT/OMCI ACS profile.
   - On the first session with it, acsd accepts only if the serial matches
     an ONT TikMan knows. It then sets unique per-device
     `ManagementServer.Username/Password` and
     `ConnectionRequestUsername/Password`, and from then on refuses the
     bootstrap credential for that device.
   - Unknown serials are admitted and linked to their ONT once it is in
     `onts` (changed 2026-11-29, see Phase 1 as built). A second device
     claiming an ONT another device holds is stored `quarantined`: no tasks
     run, and an admin approves or deletes it.
3. **ACS → CPE (Connection Request).** Digest with the device's own
   credential. The CR URL host must be inside the configured
   `ACS_CR_ALLOWED_CIDRS`, so no SSRF via a forged Inform.
4. **Input.**
   - `encoding/xml` (no external entities); any `<!DOCTYPE` is rejected.
   - Body and size limits as above; per-IP rate limit on failed auth.
5. **Secrets.** All passwords encrypted with `utils.Encrypt` and
   `ENCRYPTION_KEY`. Parameters whose path ends in `Password`/`KeyPassphrase`
   are stored encrypted and never returned by the list API. WiFi keys are
   shown only via an explicit "lihat" action, which is audited.
6. **Roles.** viewer/cs: read and summon; technician: refresh, reboot, set
   WiFi/PPPoE; admin: factory reset, quarantine approval, profiles.
   Every task is an `audit_logs` row (old/new value).
7. **TLS.** HTTPS listener optional (`ACS_TLS_CERT/KEY`) for CPEs that
   support it; HTTP is allowed only on the restricted port.

## Testing

- Unit: SOAP encode/decode against recorded Inform and response fixtures
  per vendor (`internal/acs/testdata/<vendor>/*.xml`, captured from the test
  ONTs); serial normaliser; task state machine; digest auth.
- Session test: an in-process fake CPE (`httptest`) runs Inform → tasks →
  204, including cookie-less CPEs, faults and retries.
- `cmd/cpesim`: a small CPE simulator for manual runs.
- Field: 1–2 test ONTs per vendor against acsd before any cutover.

## Rollout

1. acsd on the test port; point test ONTs at it (ACS URL via OLT/OMCI).
2. Phase 2 UI; then provisioning per vendor, ZTE first.
3. Per OLT: change ACS URL in the OLT/OMCI profile; watch informs and
   faults.
4. All ONTs on acsd → stop and delete GenieACS (CT120) and its UI patches.

## Phase 1 as built

- Sessions are in memory (single acsd instance), not a Postgres advisory
  lock; a task failed in a session waits for the next one.
- Body limit 4 MB (a full GetParameterValues of a TR-098 tree can pass 2 MB).
- No `cmd/cpesim`: the fake CPE lives in the tests.
- Summon, refresh and reboot have a UI since Phase 2a (`/acs` and
  `/acs/:id`); set WiFi (SSID, WPA passphrase, on/off per SSID) and set PPPoE
  (per PPP connection, never the TR069 one) since Phase 2b, for technicians
  and admins. Factory reset still has none. A `set` payload's passwords are
  encrypted; acsd stores the values the CPE accepted, so the page shows them
  without a refresh.
- Bootstrap admits any serial, GenieACS-style (2026-11-29: the HSGQ KRY OLT
  was not in TikMan, and requiring it first blocked the cutover; the source
  allowlist and the isolated TR-069 VLAN gate who can reach acsd). A known
  ONT stays with the first device that claimed it; later claimants are
  quarantined. Per-ONT bootstrap secrets would close that.
- Connection Request targets are not tied to the Inform's source address:
  behind Cariu's NAT the ACS sees the router, not the ONT. The CIDR allowlist
  is the guard.

## Decisions

- **Port:** `ACS_CWMP_PORT=47391`. Rarely used: not 7547, not in the k3s
  NodePort range (30000–32767) on radpro, not Jenkins 8080. Check that it is
  free on the host before deploying.
- **First test site:** ONTs behind the HSGQ OLT KRY at Cariu (192.168.72.2).
  Their ACS URL and bootstrap credential are set in that OLT's TR-069
  profile. Test serials are picked from that OLT.
- **TLS:** unknown whether these ONTs accept HTTPS. Phase 1 serves HTTP on the
  restricted port; HTTPS is tried against the test ONTs and kept only for
  models that work.

## Open questions

- Test serials (pick 1–2 from the HSGQ KRY OLT).
- ZTE C300 rollout: `tr069-mgmt` via OMCI, after the HSGQ test passes.
