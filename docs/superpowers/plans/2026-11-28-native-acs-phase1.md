# Native ACS — Phase 1 (acsd engine) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A TR-069 ACS in Go (`cmd/acsd`) that registers ONTs, stores their
parameter tree, runs queued tasks, sends Connection Requests and locks every
ONT onto its own credentials, ready for a field test against the HSGQ KRY
ONTs at Cariu.

**Architecture:** `internal/acs` holds the CWMP codec, digest auth, the session
engine and a GORM store; `cmd/acsd` serves it on `ACS_CWMP_PORT` (47391). Tasks
are rows in `acs_tasks`, and the device id is published on Redis `acs:wake` to
trigger a Connection Request. No UI in this phase: tasks are inserted with SQL
and woken with `redis-cli PUBLISH` during the field test.

**Tech Stack:** Go 1.26, net/http, encoding/xml, GORM (Postgres; SQLite in
tests), go-redis v9, testify. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-11-28-native-acs-design.md`

## Global Constraints

- No GenieACS code, API compatibility or data.
- No new Go dependencies (CLAUDE.md: new deps need approval).
- Files ≤ 350 lines, functions ≤ 50 lines, nesting ≤ 3 levels, constants for
  magic values (CLAUDE.md).
- Models: no GORM relationship fields; UUID PKs with `BeforeCreate`;
  `TableName()`; registered in `models.AutoMigrate`. FKs in SQL migration
  `85_acs.sql` (switch-module pattern).
- Secrets: `utils.Encrypt/Decrypt` with `cfg.EncryptionKey`.
- Defaults: port `47391`; body limit 4 MB; session idle 60 s; 200 RPCs per
  session; task expiry 24 h; 3 attempts; events kept 30 days; periodic
  inform interval set to 300 s.
- Accept CWMP namespaces `urn:dslforum-org:cwmp-1-0` … `-1-4`; reply in the
  namespace the CPE used.
- Tests: `go test ./internal/acs/... -race`; CI gates `go vet`, `gofmt -s`.

## Review Focus

1. CPE never sends a cookie → the session must continue on the same TCP
   connection, not restart with a new Inform. (Task 6)
2. CPE answers a task with a SOAP Fault, or with an unexpected response type
   → the task fails or retries; the session continues and does not panic. (Task 6)
3. Two sessions for the same device at once (Inform retry while the old
   session is still open) → the second one gets 503, not interleaved RPCs. (Task 6)
4. Inform with bootstrap credential for a serial TikMan does not know, or for
   a device already rotated → no tasks run, `quarantined` or 401. (Task 7)
5. Connection Request URL pointing outside `ACS_CR_ALLOWED_CIDRS` (e.g.
   `http://127.0.0.1:8080/`) → refused without a request being sent. (Task 8)

---

### Task 1: Models, migration, config

**Files:**
- Create: `backend/internal/models/acs.go`, `backend/internal/models/acs_test.go`,
  `backend/migrations/85_acs.sql`
- Modify: `backend/internal/models/models.go` (AutoMigrate list),
  `backend/internal/config/config.go` (+ ACS fields), `.env.example`

**Interfaces:**
- Produces:
  - `models.ACSDevice` (table `acs_devices`). Fields: `ID`, `DeviceKey`
    (unique), `OUI`, `ProductClass`, `SerialNumber`, `Manufacturer`,
    `DataModel string` (`"tr098"`|`"tr181"`), `SoftwareVersion`,
    `RemoteIP`, `LastInformAt *time.Time`, `LastBootAt *time.Time`,
    `ONTID *uuid.UUID`, `State ACSDeviceState`, `CWMPUsername` (unique where
    non-empty), `CWMPPasswordEnc`, `CRURL`, `CRUsername`, `CRPasswordEnc`,
    timestamps.
  - `models.ACSDeviceState` constants: `ACSStateQuarantined`,
    `ACSStateActive`, `ACSStateDisabled`.
  - `models.ACSParameter` (table `acs_parameters`). PK `(DeviceID, Path)`.
    Fields: `Value`, `Type`, `Writable *bool`, `Secret bool`, `UpdatedAt`.
  - `models.ACSTask` (table `acs_tasks`). Fields: `ID`, `DeviceID`,
    `Kind ACSTaskKind`, `Payload datatypes.JSON`, `Status ACSTaskStatus`,
    `Attempts int`, `FaultCode string`, `FaultString string`,
    `CreatedBy *uuid.UUID`, `CreatedAt`, `DoneAt *time.Time`.
  - `ACSTaskKind`: `refresh`, `get`, `set`, `add_object`, `delete_object`,
    `reboot`, `factory_reset`, `rotate_credentials`.
  - `ACSTaskStatus`: `queued`, `sent`, `done`, `failed`, `expired`.
  - `models.ACSEvent` (table `acs_events`): `ID`, `DeviceID`,
    `Events datatypes.JSON`, `RemoteIP`, `At`.
  - `config.Config` fields: `ACSCWMPPort int` (default 47391),
    `ACSBootstrapUsername`, `ACSBootstrapPassword`,
    `ACSCRAllowedCIDRs []string`.

- [ ] **Step 1: Write failing test** `TestACSModels_Migrate` in `acs_test.go`
  (SQLite `:memory:`, `models.AutoMigrate`): create a device; a second device
  with the same `DeviceKey` errors; a parameter `(device, "Device.X")` upserted
  twice leaves one row; a task saved with `Kind=reboot` reads back
  `Status=queued` by default.
- [ ] **Step 2: Run** `cd backend && go test ./internal/models -run TestACSModels -v` → FAIL (undefined types).
- [ ] **Step 3: Implement** the models, add them to `AutoMigrate`, and write
  `85_acs.sql`: FKs `acs_parameters/acs_tasks/acs_events.device_id →
  acs_devices(id) ON DELETE CASCADE`, `acs_devices.ont_id → onts(id) ON DELETE
  SET NULL`, and index `acs_tasks (device_id, status, created_at)`. Add config
  fields (viper keys `ACS_CWMP_PORT`, `ACS_BOOTSTRAP_USERNAME`,
  `ACS_BOOTSTRAP_PASSWORD`, `ACS_CR_ALLOWED_CIDRS` comma-separated) and the
  matching `.env.example` lines. No validation in `validateConfig`; acsd checks
  its own vars (Task 9), so api and worker are unaffected.
- [ ] **Step 4: Run** the test → PASS; `go build ./...` → OK.
- [ ] **Step 5: Commit** `feat(acs): models, migration and config`.

### Task 2: CWMP SOAP codec

**Files:**
- Create: `backend/internal/acs/soap.go`, `soap_rpc.go`, `soap_test.go`,
  `testdata/inform_tr098.xml`, `testdata/inform_tr181.xml`,
  `testdata/gpv_response.xml`, `testdata/fault.xml`

**Interfaces:**
- Produces:
  - `type Envelope struct { NS string; ID string; Body any }`
  - `func Decode(r io.Reader) (*Envelope, error)`. An empty body returns
    `(nil, nil)`. `ErrDoctype` is returned for any `<!DOCTYPE`, `ErrNamespace`
    for an unknown cwmp namespace.
  - `func Encode(w io.Writer, e *Envelope) error`
  - Body types (CPE → ACS):
    - `Inform{DeviceID DeviceID; Events []string; ParameterList []ParamValue}`
    - `GetParameterNamesResponse{Params []ParamInfo}`
    - `GetParameterValuesResponse{Params []ParamValue}`
    - `SetParameterValuesResponse{Status int}`
    - `AddObjectResponse{InstanceNumber int; Status int}`
    - `DeleteObjectResponse{Status int}`
    - `RebootResponse{}`, `FactoryResetResponse{}`
    - `TransferComplete{CommandKey string; FaultCode string}`
    - `Fault{Code string; String string; SetFaults []SetFault}`
  - Body types (ACS → CPE): `InformResponse{}`, `GetParameterNames{Path
    string; NextLevel bool}`, `GetParameterValues{Names []string}`,
    `SetParameterValues{Params []ParamValue; Key string}`,
    `AddObject{Path, Key string}`, `DeleteObject{Path, Key string}`,
    `Reboot{Key string}`, `FactoryReset{}`, `TransferCompleteResponse{}`.
  - `ParamValue{Name, Value, Type string}` (Type `xsd:string` etc.);
    `ParamInfo{Name string; Writable bool}`;
    `DeviceID{Manufacturer, OUI, ProductClass, SerialNumber string}`.

- [ ] **Step 1: Write failing tests** in `soap_test.go`:
  - `TestDecodeInform_TR098`: fixture gives Manufacturer `"HSGQ"`, OUI
    `"001122"`, Events `["0 BOOTSTRAP","1 BOOT"]`, a parameter
    `InternetGatewayDevice.ManagementServer.ConnectionRequestURL`, NS
    `urn:dslforum-org:cwmp-1-0`, and the cwmp:ID.
  - `TestDecodeInform_TR181`: root `Device.`, NS `-1-2`.
  - `TestDecodeFault`: Code `"9005"`, SetFaults with the parameter name.
  - `TestDecodeEmpty`: empty body → `(nil, nil)`.
  - `TestDecodeRejectsDoctype`: `errors.Is(err, ErrDoctype)`.
  - `TestEncodeEchoesNamespaceAndID`: encoding `GetParameterValues` with NS
    `-1-2` and ID `"42"` → output contains `xmlns:cwmp="urn:dslforum-org:cwmp-1-2"`
    and `<cwmp:ID soap:mustUnderstand="1">42</cwmp:ID>`, and decodes back.
  - `TestEncodeSetParameterValuesTypes`: an `xsi:type="xsd:unsignedInt"`
    attribute is present on the value.
- [ ] **Step 2: Run** `go test ./internal/acs -run 'TestDecode|TestEncode' -v` → FAIL.
- [ ] **Step 3: Implement.** Decode by scanning tokens to the Body's first
  element, then dispatch on its local name to `DecodeElement`. Match the cwmp
  namespace by prefix list, not by fixed prefix string. Fixtures are written
  from TR-069 Amendment 6 examples; add real captures from the field test
  alongside them later.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(acs): CWMP SOAP codec`.

### Task 3: Serial normaliser and ONT linking

**Files:**
- Create: `backend/internal/acs/serial.go`, `serial_test.go`

**Interfaces:**
- Produces:
  - `func NormalizeSerial(s string) string`
  - `func LinkONT(db *gorm.DB, serial string) (*uuid.UUID, error)`, which
    returns nil when there is no unique match.

- [ ] **Step 1: Write failing tests**:
  - Table test: `"zteg c1234567"`→`"ZTEGC1234567"`;
    `"5A544547C1234567"`→`"ZTEGC1234567"`; `"48575443ABCDEF01"`→`"HWTCABCDEF01"`;
    `"C1234567"`→`"C1234567"`; `"1234567890"`→`"1234567890"` (unknown form
    unchanged).
  - `TestLinkONT`: an ONT with serial `ZTEGC1234567` links from
    `5A544547C1234567`; an 8-char suffix links only when exactly one ONT ends
    with it; two ONTs sharing a suffix → nil.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
  - Uppercase and strip spaces.
  - A 16-hex-char value whose first 8 hex decode to 4 ASCII letters becomes
    vendor + last 8.
  - `LinkONT` tries an exact match on `onts.serial_number` (uppercased) first,
    then the 8-char suffix (`LIKE '%' || ?`, limit 2).
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(acs): serial normaliser and ONT link`.

### Task 4: Digest auth (server and client) and auth rate limit

**Files:**
- Create: `backend/internal/acs/digest.go`, `digest_client.go`,
  `ratelimit.go`, `digest_test.go`

**Interfaces:**
- Produces:
  - `type DigestServer struct{...}`, `func NewDigestServer(realm string) *DigestServer`
  - `func (d *DigestServer) Challenge(w http.ResponseWriter)` sets
    `WWW-Authenticate: Digest realm=..., qop="auth", nonce=..., algorithm=MD5`
    and writes 401. Nonces live 5 min, in memory.
  - `func ParseDigest(h string) (DigestCreds, bool)`, where
    `DigestCreds{Username, Realm, Nonce, URI, Response, QOP, NC, CNonce string}`
  - `func (d *DigestServer) Verify(c DigestCreds, method, password string) bool`
    checks that the nonce is known and unexpired.
  - `func DigestGet(ctx context.Context, client *http.Client, url, user, pass string) (int, error)`
    sends a GET; on a 401 Digest challenge it retries once with credentials.
  - `type AuthLimiter`, `func NewAuthLimiter(max int, window, ban time.Duration) *AuthLimiter`,
    `Fail(ip string)`, `Blocked(ip string) bool`. Production values: 20
    failures / 5 min → blocked 10 min.

- [ ] **Step 1: Write failing tests**:
  - `TestDigestRFC2617Vector`: realm `testrealm@host.com`, user `Mufasa`, pass
    `Circle Of Life`, nonce `dcd98b7102dd2f0e8b11d0f600bfb0c093`, uri
    `/dir/index.html`, nc `00000001`, cnonce `0a4f113b` → response
    `6629fae49393a05397450978507c4ef1`. Inject the nonce via a test helper
    that marks it issued.
  - `TestDigestWrongPassword` → false.
  - `TestDigestUnknownNonce` → false.
  - `TestDigestGetAgainstServer`: an httptest server using `DigestServer`
    returns 200 to `DigestGet` with the right password and 401 with the wrong
    one.
  - `TestAuthLimiter`: 3 fails with max 3 → blocked; after ban (injected
    clock) → not blocked.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement** with `crypto/md5`, comparing via
  `subtle.ConstantTimeCompare`. Give the limiter a `now func() time.Time`
  field for tests.
- [ ] **Step 4: Run** `go test ./internal/acs -run 'TestDigest|TestAuthLimiter' -race -v` → PASS.
- [ ] **Step 5: Commit** `feat(acs): digest auth and auth limiter`.

### Task 5: Store

**Files:**
- Create: `backend/internal/acs/store.go`, `store_tasks.go`, `store_test.go`

**Interfaces:**
- Consumes: Task 1 models; Task 2 `Inform`, `ParamValue`, `ParamInfo`;
  Task 3 `LinkONT`.
- Produces:
  - `type Store struct{ DB *gorm.DB; Key string }`, where `Key` is the
    encryption key.
  - `func (s *Store) DeviceByUsername(u string) (*models.ACSDevice, error)`
  - `func (s *Store) UpsertFromInform(in *Inform, remoteIP string) (*models.ACSDevice, bool, error)`.
    It returns `created=true` for a new device and sets `DataModel`,
    `SoftwareVersion`, `CRURL`, `LastInformAt`, `LastBootAt` (on `1 BOOT`),
    and `ONTID` via `LinkONT` when nil. It also writes an `acs_events` row and
    saves `ParameterList` through `SaveValues`.
  - `func (s *Store) SaveValues(deviceID uuid.UUID, ps []ParamValue) error`.
    Paths whose last segment ends in `Password`, `KeyPassphrase`,
    `PreSharedKey` or `WEPKey` are stored encrypted with `Secret=true`.
    Empty-value secrets are stored empty.
  - `func (s *Store) SaveNames(deviceID uuid.UUID, ps []ParamInfo) error` (sets `Writable`)
  - `func (s *Store) DevicePassword(d *models.ACSDevice) (string, error)` decrypts `CWMPPasswordEnc`.
  - `func (s *Store) SetCredentials(id uuid.UUID, user, pass, crUser, crPass string) error`
    encrypts both passwords and sets `State=active`.
  - `func (s *Store) NextTask(deviceID uuid.UUID) (*models.ACSTask, error)`.
    It first marks queued tasks older than 24 h `expired`, then returns the
    oldest queued task with `Status=sent` and `Attempts++`, or nil.
  - `func (s *Store) FinishTask(id uuid.UUID) error`, which sets `done` and `DoneAt`.
  - `func (s *Store) FailTask(id uuid.UUID, code, msg string, retry bool) error`.
    With `retry` and attempts < 3 it goes back to `queued`, otherwise `failed`.
  - `func (s *Store) Enqueue(deviceID uuid.UUID, kind models.ACSTaskKind, payload any) error`
  - `func (s *Store) PurgeEvents(before time.Time) (int64, error)`

- [ ] **Step 1: Write failing tests** (SQLite + AutoMigrate, key = 32-byte test key):
  - `TestUpsertFromInform_NewThenExisting`: the first call creates the device
    with DeviceKey `"001122-HG6143D-HSGQ12345678"` and DataModel `tr098`; the
    second returns `created=false` and updates `LastInformAt`; there are 2
    `acs_events` rows.
  - `TestUpsertLinksONT`: an existing ONT with matching serial → `ONTID` set.
  - `TestSaveValuesEncryptsSecrets`: `...PreSharedKey.1.KeyPassphrase` is
    stored ≠ plaintext, `Secret=true`, and decrypts back; `...SSID` is stored
    plain.
  - `TestTaskLifecycle`: enqueue two tasks → NextTask returns the older one
    with `sent`, attempts 1; `FailTask(retry=true)` puts it back to `queued`;
    after the 3rd failure it is `failed`; `FinishTask` → `done`.
  - `TestNextTaskExpires`: a task created 25 h ago → `expired`, NextTask nil.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**, with upserts via `clause.OnConflict`. The
  `NextTask` claim runs in one transaction.
- [ ] **Step 4: Run** `go test ./internal/acs -run 'TestUpsert|TestSave|TestTask|TestNextTask' -v` → PASS.
- [ ] **Step 5: Commit** `feat(acs): device, parameter and task store`.

### Task 6: Session engine and HTTP handler

**Files:**
- Create: `backend/internal/acs/server.go`, `session.go`, `rpc.go`,
  `server_test.go`, `fakecpe_test.go`

**Interfaces:**
- Consumes: Tasks 2, 4, 5.
- Produces:
  - `type Server struct{ Store *Store; Digest *DigestServer; Limiter *AuthLimiter; Auth Authenticator; Logger *zap.Logger }`
  - `func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request)`
  - `type Authenticator interface { Authenticate(r *http.Request, in *Inform) (*models.ACSDevice, AuthResult) }`,
    where `AuthResult` is one of `AuthOK`, `AuthChallenge`, `AuthDenied`.
    Task 7 provides the real one. Tests use an allow-all stub; the interface
    exists because the session engine is tested without bootstrap logic.
  - `func taskRPCs(t *models.ACSTask, d *models.ACSDevice) ([]any, error)`
    maps a task to its RPC body or bodies:
    - `refresh` → `GetParameterNames{root, false}` then
      `GetParameterValues{[root]}`;
    - `get` → GPV(payload.names);
    - `set` → SPV(payload.params);
    - `add_object` and `delete_object`;
    - `reboot` → `Reboot{Key: task id}`;
    - `factory_reset`;
    - `rotate_credentials` → SPV of the four ManagementServer
      credential params (payload).
  - `const maxBody = 4 << 20; sessionIdle = 60 * time.Second; maxRPCs = 200`

Session behaviour (the part tests pin):
- A POST with a body and no session must be an Inform; anything else → 400.
- After the Inform, `Authenticate`:
  - Challenge → `Digest.Challenge`.
  - Denied → 401 and `Limiter.Fail`. A blocked IP gets 429 before parsing.
- On a new session, set cookie `acs_session=<random 16-byte hex>` and reply
  `InformResponse` (MaxEnvelopes 1). For a CPE that sent no cookie, keep the
  session keyed by `r.RemoteAddr` (the same TCP connection) as well.
- Each later POST: record the response to the in-flight RPC, then send the
  next one:
  - Response matches → advance the task's RPC list. On the last RPC,
    `FinishTask` and store data (GPN → `SaveNames`, GPV → `SaveValues`).
  - Fault 9005/9002/9003 → `FailTask(retry=false)`; other faults →
    `retry=true`.
  - Wrong response type → `FailTask(retry=true)`.
  - `TransferComplete` from the CPE → reply `TransferCompleteResponse`.
- When there are no more tasks, or after `maxRPCs`, reply `204` and drop the
  session.
- One live session per device: a new Inform for a device with an open,
  non-idle session → 503 with `Retry-After: 30`.
- Sessions idle > 60 s are dropped by a sweep; a `sent` task they held goes
  back via `FailTask(retry=true)`.
- shortcut: sessions are in memory, so acsd runs as a single instance;
  move to a Postgres advisory lock before scaling acsd out.

- [ ] **Step 1: Write the fake CPE helper** in `fakecpe_test.go`:
  `type fakeCPE struct{ srv *httptest.Server; jar bool; script func(req any) any }`
  and `func (f *fakeCPE) run(t *testing.T, inform *Inform) []any`. The helper
  posts the Inform, then empty or scripted responses until 204, and returns
  every RPC the ACS sent. With `jar=false` it reuses one connection and sends
  no cookie.
- [ ] **Step 2: Write failing tests** in `server_test.go`:
  - `TestSession_InformOnly`: no tasks → sequence `[InformResponse]`, then 204.
  - `TestSession_RefreshTask`: a queued refresh → GPN(`InternetGatewayDevice.`),
    GPV; the parameters are saved with Writable flags; the task is `done`.
  - `TestSession_NoCookieSameConnection` (Review Focus 1): `jar=false` still
    runs the task and does not demand a new Inform.
  - `TestSession_FaultNoRetry` (Review Focus 2): the CPE answers SPV with
    Fault 9005 → the task is `failed`, FaultCode `9005`, session ends 204.
  - `TestSession_WrongResponseType` (Review Focus 2): GPV answered with
    `RebootResponse` → the task is back to `queued` with attempts 1, no panic.
  - `TestSession_Concurrent` (Review Focus 3): second Inform for the same
    device while the first session is open → 503.
  - `TestSession_NonInformFirst`: an empty POST with no session → 400.
  - `TestSession_BodyTooLarge`: 5 MB body → 413.
  - `TestSession_BlockedIP`: Limiter blocked → 429.
- [ ] **Step 3: Run** `go test ./internal/acs -run TestSession -race -v` → FAIL.
- [ ] **Step 4: Implement** `server.go` (HTTP, limits, cookie and
  connection lookup), `session.go` (state, in-flight RPC, sweep) and
  `rpc.go` (`taskRPCs`, response handling).
- [ ] **Step 5: Run** → PASS, with `-race`.
- [ ] **Step 6: Commit** `feat(acs): CWMP session engine`.

### Task 7: Bootstrap auth, quarantine, credential rotation, auto refresh

**Files:**
- Create: `backend/internal/acs/auth.go`, `provision.go`, `auth_test.go`

**Interfaces:**
- Consumes: Task 4 `DigestServer`, `ParseDigest`; Task 5 Store;
  Task 6 `Authenticator`.
- Produces:
  - `type BootstrapAuth struct{ Store *Store; Digest *DigestServer; Username, Password string }`
    implements `Authenticator`. It works as follows:
    1. No Authorization header → Challenge.
    2. Username = bootstrap: verify against the bootstrap password. The
       device from Inform must have no credentials yet (`CWMPUsername` empty),
       else Denied. When the device is new and `ONTID` is nil (unknown
       serial) → store it `quarantined` and return Denied. A known serial →
       OK.
    3. Any other username: `DeviceByUsername` must exist, digest must verify
       with `DevicePassword`, and the Inform DeviceKey must equal the
       device's, else Denied. `quarantined`/`disabled` → Denied.
  - `func OnInform(s *Store, d *models.ACSDevice, in *Inform) error`, called
    by Server after auth OK:
    - A device with no CWMPUsername → enqueue `rotate_credentials` with
      generated `acs-<serial>` and a 24-byte random password (base64url),
      plus `ConnectionRequestUsername=cr-<serial>` and a random CR password.
      It also sets `PeriodicInformEnable=true` and
      `PeriodicInformInterval=300`.
    - Event `0 BOOTSTRAP` or `1 BOOT`, or a device with zero parameters →
      enqueue `refresh` (unless one is already queued).
  - On `rotate_credentials` done (`SetParameterValuesResponse` Status 0 or 1),
    Server calls `Store.SetCredentials` with the payload values. Only then is
    the bootstrap credential refused for this device.
  - `func ManagementPaths(dataModel string) (user, pass, crUser, crPass, periodicEnable, periodicInterval string)`
    returns paths under `InternetGatewayDevice.ManagementServer.` or
    `Device.ManagementServer.`.

- [ ] **Step 1: Write failing tests** (real Server + fakeCPE + BootstrapAuth,
  computing the digest in the fake CPE):
  - `TestBootstrap_KnownSerialRotates`: a known ONT serial, bootstrap creds →
    the RPCs include SPV with the four ManagementServer params and
    PeriodicInformInterval `300`; after the session the device is `active`,
    the stored password decrypts to the value sent.
  - `TestBootstrap_UnknownSerialQuarantined` (Review Focus 4): unknown serial
    → 401, device `quarantined`, zero tasks enqueued.
  - `TestBootstrap_RefusedAfterRotation` (Review Focus 4): the rotated device
    tries bootstrap creds again → 401.
  - `TestDeviceCreds_WrongDeviceKey`: valid creds of device A with Inform of
    device B → 401.
  - `TestOnInform_RefreshOnBoot`: event `1 BOOT` → one queued refresh;
    a second Inform doesn't add a duplicate.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**, using `crypto/rand` for passwords.
- [ ] **Step 4: Run** `go test ./internal/acs -race -v` → all PASS.
- [ ] **Step 5: Commit** `feat(acs): bootstrap auth, quarantine and credential rotation`.

### Task 8: Connection Request and wake

**Files:**
- Create: `backend/internal/acs/connreq.go`, `connreq_test.go`

**Interfaces:**
- Consumes: Task 4 `DigestGet`; Task 5 Store.
- Produces:
  - `type ConnReq struct{ Store *Store; Allowed []*net.IPNet; Client *http.Client }`
  - `func ParseCIDRs(list []string) ([]*net.IPNet, error)`
  - `func (c *ConnReq) Wake(ctx context.Context, deviceID uuid.UUID) error`.
    It loads the device and requires state `active` and a non-empty CRURL.
    The URL must parse, the scheme must be `http`/`https`, and the host must
    be an IP literal inside `Allowed` (`ErrCRNotAllowed`). It then runs
    `DigestGet` with the CR creds; 200 or 204 counts as success. Client
    timeout 5 s, no redirects (`CheckRedirect` returns
    `http.ErrUseLastResponse`).
  - `const WakeChannel = "acs:wake"`
  - `func (c *ConnReq) Listen(ctx context.Context, rdb *redis.Client, log *zap.Logger)`
    subscribes and calls `Wake` for each payload parsed as a UUID. Errors are
    logged, never fatal.

- [ ] **Step 1: Write failing tests**:
  - `TestWake_Success`: an httptest CPE behind DigestServer with the device's
    CR creds; Allowed = `127.0.0.0/8` → nil error, CPE hit once
    authenticated.
  - `TestWake_RefusedOutsideCIDR` (Review Focus 5): CRURL
    `http://127.0.0.1:8080/`, Allowed `10.0.0.0/8` → `ErrCRNotAllowed`, and
    the test server records zero requests.
  - `TestWake_HostnameRefused`: `http://localhost:1/` → `ErrCRNotAllowed`.
  - `TestWake_Quarantined` → error, no request.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.** `Listen` has no unit test (it needs live Redis;
  the repo's Redis tests need a server). It is exercised in the field test.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(acs): connection request with CIDR guard`.

### Task 9: `cmd/acsd`, container, docs

**Files:**
- Create: `backend/cmd/acsd/main.go`
- Modify:
  - `backend/Dockerfile.worker` (add a `go build -o acsd ./cmd/acsd` line and
    copy it like trapd);
  - `docker-compose.yml` (service `acsd`);
  - `CLAUDE.md` (entry point line);
  - the spec (Phase 1 shortcuts).

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1: Implement `main.go`**, following `cmd/trapd/main.go`:
  - Startup: `config.Load`, zap, `database.Connect`, Redis client (the same
    options api uses).
  - Refuse to start (fatal) if `ACS_BOOTSTRAP_USERNAME` or
    `ACS_BOOTSTRAP_PASSWORD` is empty, or `ACS_CR_ALLOWED_CIDRS` is empty or
    invalid.
  - `http.Server{Addr: ":"+port, ReadHeaderTimeout: 10s, ReadTimeout: 30s,
    WriteTimeout: 30s, IdleTimeout: 90s}`.
  - Background loops: `ConnReq.Listen`, plus a daily `PurgeEvents(now-30d)`.
  - Graceful shutdown on SIGTERM.
- [ ] **Step 2: Compose service** `acsd`:
  - Build from `Dockerfile.worker`, `entrypoint ["./acsd"]`.
  - Not in api's namespace. Ports `"${ACS_CWMP_PORT:-47391}:47391"`.
  - Env: DB, Redis, `ENCRYPTION_KEY`, `SESSION_SECRET`, the four `ACS_*` vars.
  - `depends_on` api healthy (api runs the migrations).
- [ ] **Step 3: Docs.**
  - CLAUDE.md entry-points: one bullet for `cmd/acsd/main.go`. It should say
    that port 47391 must be firewalled to ONT management ranges on the host
    and in the provider firewall.
  - Spec: under Phase 1, record the shortcuts: in-memory sessions (single
    instance), 4 MB body, no `cmd/cpesim` (fake CPE lives in tests), and
    tasks inserted by SQL until Phase 2.
- [ ] **Step 4: Verify.**
  - `cd backend && gofmt -s -l . && go vet ./... && go test ./... -race` →
    no files listed, vet clean, all PASS.
  - `go build ./cmd/acsd` → OK.
  - `docker compose config -q` → OK.
- [ ] **Step 5: Commit** `feat(acs): acsd entry point and compose service`.

## Field test (after Phase 1, needs the user's go each step — not part of the tasks)

1. On radpro, check that 47391 is free; set the `ACS_*` vars in
   `/opt/tikman/.env`; firewall 47391 to the HSGQ KRY ONT management range.
   Deploy.
2. On the HSGQ KRY OLT, point one test ONT's TR-069 profile at
   `http://113.192.0.4:47391/` with the bootstrap credential.
3. Watch `acs_devices`/`acs_events`. Expect: rotation done, state `active`,
   refresh done. Capture the real Inform XML into `testdata/`.
4. `INSERT` a reboot task, then `redis-cli PUBLISH acs:wake <id>`. Expect the
   ONT to reboot and inform `1 BOOT`.
