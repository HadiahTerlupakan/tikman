# ACS Phase 2a: device list and detail pages — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A "ACS" menu in TikMan listing every CPE acsd manages, with a detail page per device (WAN/PPPoE, WiFi, LAN hosts, optics, tasks, raw parameters) and three actions: summon, refresh, reboot.

**Architecture:**
- The api reads the `acs_*` tables acsd already writes, through a new `services.ACSDeviceService` that reuses `acs.Store` for queueing.
- Actions are `acs_tasks` rows plus a publish of the device id on Redis `acs:wake`. acsd then sends the Connection Request; the api never talks CWMP.
- A pure summariser turns the stored TR-098 parameter tree into the fields the pages show.

**Tech Stack:** Go (gin, GORM, go-redis), React + TypeScript (antd, React Query, Vitest).

**Spec:** `docs/superpowers/specs/2026-11-28-native-acs-design.md` (section "Delivered in phases", item 2; "Security" items 5–6).

## Scope

In scope:
- the device list;
- the device detail page;
- the actions summon, refresh and reboot.

Out of scope, each for a later plan:
- set WiFi, set PPPoE, factory reset;
- the "lihat" action for WiFi keys;
- quarantine approval;
- the ACS tab on the ONT page, which waits until the HSGQ KRY OLT is in TikMan;
- TR-181 summaries.

## Global Constraints

- Secrets never leave the api. Parameters with `secret = true` come back with an empty `value` and `secret: true` (spec Security 5: "never returned by the list API").
- Roles (spec Security 6):
  - viewer and cs: read and summon;
  - technician: also refresh and reboot;
  - admin: everything.
- Every action writes an `audit_logs` row through `AuditService.Log`. The resource type is `"acs_device"`; the action is one of `"acs_summon"`, `"acs_refresh"` or `"acs_reboot"`.
- The repository is public. Fixtures and the plan use invented serials, SSIDs and PPPoE names, never ones read from production.
- CLAUDE.md limits apply: 350 lines per file, 50 lines per function, 3 levels of nesting. API JSON is snake_case, and the frontend converts it with humps.
- UI copy is Indonesian, matching the rest of the app.

## Review Focus

1. **A device whose tree has no ZTE paths** (TR-181, or another vendor). The summary fields come back empty and the page shows "tidak tersedia". The raw parameter tab still works. Tests: `TestSummarize_UnknownVendorIsEmpty` (Task 1) and the detail-page test "shows tidak tersedia" (Task 6).
2. **A double-clicked reboot** must reboot once. A second refresh or reboot while one is still queued returns the queued task and does not add a new one. Test: `TestAct_DuplicateRebootReturnsQueuedTask` (Task 3).
3. **Redis is down when an action is taken.** The task stays queued and runs on the device's next periodic inform. The response says `woken: false`, and the request does not fail. Test: `TestAct_WakeFailureStillQueues` (Task 3).
4. **A secret parameter is asked for directly.** `GET .../parameters?prefix=` for a path that is a WiFi key returns `secret: true` with an empty value. Test: `TestParameters_NeverReturnSecretValues` (Task 2).
5. **An action on a quarantined or disabled device** is refused with 409 and queues nothing. Test: `TestAct_QuarantinedDeviceRefused` (Task 3).

---

### Task 1: Parameter summariser

**Files:**
- Create: `backend/internal/services/acs_summary.go`
- Test: `backend/internal/services/acs_summary_test.go`

**Interfaces:**
- Produces:
  - `func SummarizeACS(params []models.ACSParameter) ACSSummary`
  - `type ACSSummary struct`, with these fields:
    - `UptimeSeconds *int64`
    - `WAN []ACSWan`
    - `WiFi []ACSWifi`
    - `Hosts []ACSHost`
    - `Optical *ACSOptical`
  - `ACSWan{Name, Kind ("ppp"|"ip"), Status, IP, Username, VLAN string; UptimeSeconds *int64}`
  - `ACSWifi{Index int; SSID, Band, Status string; Channel string; Enabled bool; Clients int}`
  - `ACSHost{HostName, IP, Interface string; Active bool}`
  - `ACSOptical{RxDBm, TxDBm, TemperatureC, VoltageV *float64}`
  - All carry snake_case `json` tags.

- [ ] **Step 1: Write the failing tests.**
  - Build the fixture as a `[]models.ACSParameter` literal of TR-098 paths. Use the same shapes acsd stored for a ZTE F609 on 2026-11-29, but with invented values.
  - `TestSummarize_ZTEF609`:
    - WAN: `WANPPPConnection.2` with Username `pelanggan-001`, Status `Connected`, ExternalIPAddress `10.10.9.9`, `X_ZTE-COM_VLANID` `217`; `WANIPConnection.1` named `omci_ipv4_dhcp_2` on VLAN `1012`. Assert `WAN` has 2 entries and the ppp entry's fields are exact.
    - WiFi: `WLANConfiguration.1` SSID `Contoh-WiFi`, Enable `1`, Status `Up`, Channel `7`, `X_ZTE-COM_RFBand` `2.4GHz`, TotalAssociations `4`; `WLANConfiguration.2` Enable `0`. Assert both are listed, ordered by index, with `Enabled` false on 2.
    - Hosts: `Hosts.Host.1..2` with HostName, IPAddress, InterfaceType `802.11`, Active `1`. Assert 2 hosts.
    - Optics:
      - `X_ZTE-COM_WANPONInterfaceConfig.RXPower` `92` → `RxDBm` ≈ −20.4;
      - `TXPower` `17407` → ≈ 2.4;
      - `TransceiverTemperature` `10351` → ≈ 40.4;
      - `SupplyVoltage` `32440` → 3.244.
      - Use `assert.InDelta(…, 0.05)` for all four.
    - `DeviceInfo.UpTime` `1216` → `UptimeSeconds` 1216.
  - `TestSummarize_UnknownVendorIsEmpty`: a TR-181 tree (`Device.DeviceInfo.UpTime` only). Assert that WAN, WiFi and Hosts are empty, `Optical` is nil, and nothing panics.
  - `TestSummarize_RxPowerZeroIsNoSignal`: `RXPower` `0` → `RxDBm` nil, because log10(0) is undefined and means no light.
- [ ] **Step 2: Run** `cd backend && go test ./internal/services/ -run TestSummarize -v`. Expected: FAIL, undefined `SummarizeACS`.
- [ ] **Step 3: Implement `SummarizeACS`.**
  - Strip the `InternetGatewayDevice.` root.
  - Match on path suffixes with `regexp`, grouping by the instance numbers.
  - The ZTE optics are raw SFF-8472 units:
    - power: dBm = 10·log10(raw·0.1 µW / 1000 µW);
    - temperature: raw/256 °C;
    - voltage: raw·100 µV.
  - Add a one-line comment that the unit was inferred from the values and still needs to be checked against the OLT (see Task 7).
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(acs): summarise a stored TR-098 tree for the UI`.

### Task 2: Read side of `ACSDeviceService`

**Files:**
- Create: `backend/internal/services/acs_device_service.go`
- Test: `backend/internal/services/acs_device_service_test.go`

**Interfaces:**
- Consumes: `SummarizeACS` (Task 1); the models `ACSDevice`, `ACSParameter`, `ACSTask` and `ACSEvent`.
- Produces:
  - `func NewACSDeviceService(db *gorm.DB, store *acs.Store, wake func(ctx context.Context, deviceID uuid.UUID) error, audit *AuditService, logger *zap.Logger) *ACSDeviceService`
  - `func (s *ACSDeviceService) List() ([]ACSDeviceRow, error)`. `ACSDeviceRow` holds ID, SerialNumber, Manufacturer, ProductClass, SoftwareVersion, State, RemoteIP, LastInformAt, ONTID, `Online bool`, `PPPoEUsername string`, `RxDBm *float64`.
  - `func (s *ACSDeviceService) Get(id uuid.UUID) (*ACSDeviceDetail, error)`. `ACSDeviceDetail` holds the row, `DataModel`, `LastBootAt`, `CRURL`, `Summary ACSSummary`, `Tasks []models.ACSTask` (newest 20, with Payload left out of JSON) and `Events []models.ACSEvent` (newest 10).
  - `func (s *ACSDeviceService) Parameters(id uuid.UUID, prefix string) ([]models.ACSParameter, error)`
  - `var ErrACSDeviceNotFound = errors.New("acs device not found")`
  - `const acsOnlineWindow = 11 * time.Minute`. That is two missed 300 s informs plus slack. `Online` is `LastInformAt` within the window.

- [ ] **Step 1: Write the failing tests.** Use the in-memory SQLite `setupTestDB` already in `services`.
  - `TestList_RowsCarrySummaryColumns`:
    - Two devices: one informed 2 min ago with a PPPoE username and RXPower params, one informed 1 h ago.
    - Assert `Online` true and false; `PPPoEUsername` filled from the PPP connection; `RxDBm` set.
    - Assert `List` reads only the summary paths, not every parameter: it uses at most two queries, checked by counting with a GORM callback.
  - `TestGet_UnknownIDIsNotFound` → `ErrACSDeviceNotFound`.
  - `TestGet_TasksNewestFirstCappedAt20`: 25 tasks → 20, newest first.
  - `TestParameters_NeverReturnSecretValues`:
    - A row `…WLANConfiguration.1.PreSharedKey.1.KeyPassphrase` with `Secret: true` and an encrypted value.
    - `Parameters(id, "InternetGatewayDevice.LANDevice")` returns it with `Value == ""` and `Secret == true`.
    - `Get` exposes no secret values anywhere: marshal it to JSON and assert the ciphertext is absent.
  - `TestParameters_PrefixFilters`: a prefix returns only paths under it, ordered by path, capped at 2000 rows.
- [ ] **Step 2: Run** `go test ./internal/services/ -run 'TestList_|TestGet_|TestParameters_' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `List`: one query on `acs_devices` with a column list; one query on `acs_parameters` with `device_id IN ?`, `secret = false` and `path LIKE '%.WANPPPConnection.%.Username' OR path LIKE '%WANPONInterfaceConfig.RXPower'`. Fold the second result through `SummarizeACS`.
  - `Parameters`: `path LIKE prefix || '%'`, with `%` and `_` escaped in the user's prefix.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(acs): list and read ACS devices for the api`.

### Task 3: Actions (summon, refresh, reboot)

**Files:**
- Modify: `backend/internal/services/acs_device_service.go`
- Create: `backend/internal/services/acs_device_actions.go`, keeping the service file under 350 lines.
- Test: `backend/internal/services/acs_device_actions_test.go`

**Interfaces:**
- Consumes: `acs.Store.Enqueue` and `acs.Store.HasQueued`; `AuditService.Log(userID, action, resourceType, resourceID, old, new)`.
- Produces:
  - `type ACSAction string`, with constants `ACSActionSummon = "summon"`, `ACSActionRefresh = "refresh"` and `ACSActionReboot = "reboot"`.
  - `func (s *ACSDeviceService) Act(ctx context.Context, id uuid.UUID, action ACSAction, actor uuid.UUID) (*ACSActionResult, error)`
  - `ACSActionResult{Task *models.ACSTask; Woken bool}`. `Task` is nil for summon.
  - `var ErrACSDeviceNotActive = errors.New("acs device is not active")`
  - `var ErrACSUnknownAction = errors.New("unknown acs action")`

- [ ] **Step 1: Write the failing tests.** Record wakes with a `wake` func that appends to a slice; for the failure test it returns an error.
  - `TestAct_RefreshQueuesAndWakes`: one `refresh` task is queued, the wake was called with the device id, `Woken` is true, and there is one audit row with action `acs_refresh` and resource `acs_device`.
  - `TestAct_SummonOnlyWakes`: no task, one wake, an audit row `acs_summon`.
  - `TestAct_DuplicateRebootReturnsQueuedTask`: two reboots in a row leave exactly one queued `reboot` task, and both results carry its ID.
  - `TestAct_WakeFailureStillQueues`: the wake returns an error, but the task is queued, `Woken` is false and `err` is nil.
  - `TestAct_QuarantinedDeviceRefused`: the device is in state `quarantined` → `ErrACSDeviceNotActive`, with no task and no wake. Same for `disabled`.
  - `TestAct_UnknownAction`: `"factory_reset"` → `ErrACSUnknownAction`, because it is not exposed in this plan.
- [ ] **Step 2: Run** `go test ./internal/services/ -run TestAct_ -v`. Expected: FAIL.
- [ ] **Step 3: Implement `Act`.**
  - Dedupe: when `HasQueued` is true, return the existing queued task.
  - Wake after the commit.
  - A wake error is logged through the service's logger, and `Woken` is set to false.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(acs): summon, refresh and reboot from TikMan`.

### Task 4: HTTP API and wiring

**Files:**
- Create: `backend/internal/api/acs_handler.go`, `backend/internal/api/acs_routes.go`
- Modify:
  - `backend/internal/api/router.go`: add one line, `h.registerACSRoutes(api, authenticated)`, next to `registerMikrotikRoutes`.
  - `backend/internal/api/router_handlers.go`: add an `acsHandler` field and build it. Use `acs.Store{DB: db, Key: cfg.EncryptionKey}`. The wake func publishes `id.String()` on `acs.WakeChannel` through `cs.redis`.
- Test: `backend/internal/api/acs_handler_test.go`

**Interfaces:**
- Consumes: `ACSDeviceService` (Tasks 2 and 3).
- Produces these routes. All are behind `authenticated`.

  | Method and path | Roles | Response |
  |---|---|---|
  | `GET /api/v1/acs/devices` | any | `200 []ACSDeviceRow` |
  | `GET /api/v1/acs/devices/:id` | any | `200 ACSDeviceDetail`; `404` |
  | `GET /api/v1/acs/devices/:id/parameters?prefix=` | any | `200 []ACSParameter` |
  | `POST /api/v1/acs/devices/:id/summon` | any | `202 ACSActionResult` |
  | `POST /api/v1/acs/devices/:id/refresh` | admin, technician | `202 ACSActionResult` |
  | `POST /api/v1/acs/devices/:id/reboot` | admin, technician | `202 ACSActionResult` |

  - `ErrACSDeviceNotActive` → `409` `{"error":"Perangkat tidak aktif di ACS"}`.
  - A malformed id → `400`.

- [ ] **Step 1: Write the failing tests.**
  - The tests build a gin engine with `registerACSRoutes` and stub authentication that sets the role.
  - `TestACSRoutes_ViewerCannotReboot` → 403.
  - `TestACSRoutes_ViewerCanSummon` → 202.
  - `TestACSRoutes_TechnicianReboots` → 202, with `woken` present in the body.
  - `TestACSHandler_NotFound` → 404.
  - `TestACSHandler_QuarantinedIs409`.
  - `TestACSHandler_BadID` → 400.
- [ ] **Step 2: Run** `go test ./internal/api/ -run 'TestACS' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - The handler takes the actor from `middleware.GetUserID(c)`.
  - Routes go in `acs_routes.go`, laid out like `router_routes_mikrotik.go`.
- [ ] **Step 4: Run** `go test ./internal/api/ -run TestACS -v && go build ./... && go vet ./...`. Expected: PASS and a clean build.
- [ ] **Step 5: Commit** `feat(api): ACS device routes`.

### Task 5: Frontend data layer, list page and menu

**Files:**
- Create:
  - `frontend/src/domain/entities/AcsDevice.ts`
  - `frontend/src/infrastructure/repositories/AcsDeviceRepository.ts`
  - `frontend/src/application/hooks/useAcsDevices.ts`
  - `frontend/src/presentation/pages/AcsDevicesPage.tsx`
  - `frontend/src/presentation/pages/__tests__/AcsDevicesPage.test.tsx`
- Modify:
  - `frontend/src/domain/entities/index.ts`: add `export * from "./AcsDevice"`.
  - `frontend/src/infrastructure/http/endpoints.ts`:
    - `ACS_DEVICES: "/api/v1/acs/devices"`
    - `ACS_DEVICE_BY_ID(id)`
    - `ACS_DEVICE_PARAMETERS(id)`
    - `ACS_DEVICE_ACTION(id, action)`
  - `frontend/src/presentation/components/layout/navigationRoutes.tsx`: `{ path: "/acs", name: "ACS", icon: <WifiOutlined /> }`, after "ONT Monitoring".
  - `frontend/src/presentation/routes/index.tsx`: lazy `AcsDevicesPage` at `/acs`.

**Interfaces:**
- Produces:
  - Types `AcsDeviceRow` and `AcsDeviceDetail`, plus `AcsSummary`, `AcsWan`, `AcsWifi`, `AcsHost`, `AcsOptical`, `AcsTask`, `AcsEvent` and `AcsParameter`. They are the camelCase mirror of Tasks 1–4.
  - `type AcsAction = "summon" | "refresh" | "reboot"`
  - `useAcsDevices()`, which refetches every 30 s.
  - `useAcsDevice(id)`, which refetches every 15 s.
  - `useAcsParameters(id, prefix)`
  - `useAcsAction(id)`, a mutation whose success invalidates the device query.

- [ ] **Step 1: Write the failing test.** In `AcsDevicesPage.test.tsx`, mock `useAcsDevices` the same way `RoutersPage.test.tsx` mocks its hook.
  - The table shows serial, model, firmware, PPPoE user, RX (`-20.4 dBm`) and last inform.
  - The status tag reads "Online" or "Offline".
  - A device with `ontId: null` carries the tag "Belum terhubung ke ONT", the wording from the spec's serial-matching section.
  - Typing in the search box filters rows by serial or PPPoE username.
  - Clicking a row navigates to `/acs/<id>`.
- [ ] **Step 2: Run** `cd frontend && npx vitest run src/presentation/pages/__tests__/AcsDevicesPage.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Use an antd `Table`, with a client-side search `Input`.
  - The summary line above the table reads `N perangkat · M online`.
- [ ] **Step 4: Run** the test, then `npm run lint && npm run format:check`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(frontend): ACS device list`.

### Task 6: Device detail page with actions

**Files:**
- Create:
  - `frontend/src/presentation/pages/AcsDeviceDetailPage.tsx`
  - `frontend/src/presentation/components/acs/AcsSummaryTab.tsx`
  - `frontend/src/presentation/components/acs/AcsTasksTab.tsx`
  - `frontend/src/presentation/components/acs/AcsParametersTab.tsx`
  - `frontend/src/presentation/components/acs/AcsActions.tsx`
  - `frontend/src/presentation/pages/__tests__/AcsDeviceDetailPage.test.tsx`
- Modify: `frontend/src/presentation/routes/index.tsx` to lazy-load `AcsDeviceDetailPage` at `/acs/:id`.

**Interfaces:**
- Consumes: the hooks and types from Task 5.

- [ ] **Step 1: Write the failing tests.**
  - The summary tab shows:
    - the PPPoE username, status and IP;
    - every SSID with band, channel and client count, with disabled SSIDs dimmed;
    - LAN hosts;
    - RX/TX dBm, temperature and voltage;
    - uptime rendered as "1 jam 3 menit".
  - "shows tidak tersedia": with an empty summary, each card says "tidak tersedia" and the page does not crash.
  - Role-based actions:
    - a viewer sees "Panggil" (summon) only;
    - a technician also sees "Refresh" and "Reboot";
    - "Reboot" asks for confirmation through `Popconfirm`, with the text "Reboot ONT ini? Pelanggan akan terputus ±1 menit".
  - After an action, a message reports the outcome:
    - with `woken: false`: "Tugas diantrekan; berjalan saat ONT inform berikutnya (≤5 menit)";
    - with `woken: true`: "ONT dipanggil".
  - The tasks tab lists kind, status, attempts, fault code and string, created and done time, followed by the recent events.
  - The parameters tab:
    - a prefix input queries `useAcsParameters`;
    - secret rows show "••••" and no value.
- [ ] **Step 2: Run** `npx vitest run src/presentation/pages/__tests__/AcsDeviceDetailPage.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Tabs: "Ringkasan", "Tugas & Riwayat", "Parameter".
  - The header shows serial, model, firmware, IP, the online tag, the last inform as a relative time, and the actions.
- [ ] **Step 4: Run** `npm test -- --run && npm run lint && npm run format:check && npm run build`. Expected: all PASS.
- [ ] **Step 5: Commit** `feat(frontend): ACS device detail and actions`.

### Task 7: Deploy and verify on radpro

**Files:**
- Modify: `CLAUDE.md`. At the end of the acsd paragraph, add one sentence: the ACS pages live at `/acs`, and their actions queue `acs_tasks` and publish on `acs:wake`.
- Modify: `docs/superpowers/specs/2026-11-28-native-acs-design.md`. In "Phase 1 as built", change "No UI: tasks are inserted with SQL … until Phase 2." to say that summon, refresh and reboot now have a UI, and that set WiFi, set PPPoE and factory reset still have none.

- [ ] **Step 1: Run the full backend gate.** `cd backend && go test ./... && go test -race ./internal/acs/ ./internal/services/ ./internal/api/ && gofmt -s -l . && go vet ./...`. Expected: no failures and an empty gofmt list.
- [ ] **Step 2: Push, then deploy** `api`, `worker` and `frontend` in the CLAUDE.md order:
  - stop `worker` and `trapd`;
  - run `up -d --no-deps --force-recreate api`, and wait for healthy;
  - run `up -d --no-deps --force-recreate worker trapd`;
  - run `up -d --no-deps --force-recreate frontend`.
  - `acsd` is untouched unless `internal/acs` changed.
- [ ] **Step 3: Check that the routes exist.** From inside `tikman-api`, `GET /api/v1/acs/devices` answers 401, not 404. Check that the worker heartbeat advances.
- [ ] **Step 4: Check the pages in the user's Chrome** through the Claude in Chrome extension (the memory note `prefer-chrome-extension`):
  - `/acs` lists the CPEs on acsd;
  - one device's detail shows its PPPoE, WiFi and RX.
- [ ] **Step 5: Check the RX conversion against the OLT.**
  - Compare one device's RX with the value the HSGQ OLT web shows for the same ONU.
  - If they differ by more than 1 dB, fix the factor in `SummarizeACS` and update its test.
- [ ] **Step 6: Commit** `CLAUDE.md` and the spec together: `docs(acs): ACS pages are live`.
