# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

TikMan is a web-based ZTE OLT (Optical Line Terminal) provisioning and monitoring system with a Go backend and React TypeScript frontend.

## Development Commands

### Backend (Go)

**Working directory:** `backend/`

**Development with hot reload:**
```bash
cd backend
air
```

**Run API directly:**
```bash
cd backend
go run cmd/api/main.go
```

**Build:**
```bash
cd backend
go build -o api ./cmd/api
```

**Tests:**
```bash
cd backend
go test ./... -v                           # All tests
go test ./internal/services/... -v         # Service layer only
go test ./... -cover -coverprofile=coverage.out  # With coverage
```

**Single test:**
```bash
cd backend
go test -v -run TestFunctionName ./internal/services/
```

### Quick Workflow

**Backend entry points:**
- `cmd/api/main.go` — HTTP API, database, Redis, and startup migrations
- `cmd/worker/main.go` — OLT/ONT polling and monitoring events. Claims work from
  the `olt_poll_jobs` queue rather than sweeping every OLT on one timer: each OLT
  has a `status` job (1 min, one SNMP table), a `metrics` job (10 min, optical
  and traffic) and a `discovery` job (6 hours, inventory). Run more than one with
  `docker compose up -d --scale worker=N worker`; they share the queue through
  `FOR UPDATE SKIP LOCKED`, and a claim keeps two workers off one chassis.
  The same loop also claims `router_poll_jobs` for MikroTik border routers:
  `interfaces` (1 min, SNMP IF-MIB), `bgp` (1 min, RouterOS REST),
  `discovery` (6 hours, REST inventory) and `routes` (1 hour: the BGP
  candidates for the prefixes holding the busiest destinations, for the
  route advice panel), which also reads the announce policy: the filter
  rules and the address lists named as `output.network`. Both queues are
  tried every pass. `routes` asks the router for one exact prefix at a time,
  each a full-table scan of about a second, within a budget of 120 queries a
  run; never list the table. flowd tags each flow with the most specific
  announced prefix holding its local address and keeps per prefix, upstream
  and direction five-minute totals in `router_flow_own_prefix` (30 days),
  which the "Prefix milik Anda" panel reads.
- `cmd/seed-events/main.go` — development event seeding utility
- `cmd/probe_hsgq/main.go` — device probe utility
- `cmd/snmpbench/main.go` — measures what an OLT's SNMP agent will serve (GETNEXT vs GETBULK at several repetition counts); must run from inside the WireGuard namespace, so it ships in the worker image
- `cmd/flowd/main.go` — IPFIX collector for the border routers' traffic
  destinations (per POP, upstream and destination AS). Its own container on
  UDP 2055, not in `api`'s namespace; built from `Dockerfile.worker`; keeps the
  iptoasn dataset (AS names) and IPinfo's Lite dataset (where each top
  destination IP is located, and the AS of addresses iptoasn files as not
  routed, such as CloudFront's edge ranges) in the `asn_data` volume. IPinfo needs
  `IPINFO_TOKEN` in the env file; without it flowd runs and the flags fall back
  to the AS's registered country. IPinfo Lite is CC BY-SA 4.0, so the top-IP
  table must keep its "Data IP oleh IPinfo" credit. It also fetches PeeringDB's
  network types daily into `asn_types` (with `PEERINGDB_API_KEY` when set;
  anonymous access is throttled to about once an hour), and keeps the Tor exit list and
  X4BNet's VPN and datacenter lists in the same volume. Those lists flag whole
  provider networks, so a CDN can read as VPN.
- `cmd/acsd/main.go` — TikMan's own TR-069 ACS (`internal/acs`). Its own
  container, built from `Dockerfile.worker`, on TCP `ACS_CWMP_PORT` (47391,
  deliberately not 7547). Firewall that port to the ONT management ranges on
  the host and at the provider. It refuses to start without
  `ACS_BOOTSTRAP_USERNAME`/`ACS_BOOTSTRAP_PASSWORD` (≥12 chars),
  `ACS_SOURCE_CIDRS` (where CPEs inform from; behind a NAT, the NAT's public
  address) and `ACS_CR_ALLOWED_CIDRS`. A CPE first informs with the bootstrap credential,
  which is accepted for any serial (like GenieACS; the device links to its
  ONT once that ONT is in `onts`) but never for an ONT another device already
  holds (that claimant is stored `quarantined`); acsd then sets
  its own CWMP and Connection Request credentials and refuses the bootstrap
  credential for it from then on, unless it comes back on bootstrap with the
  same key and ONT (an OLT re-push), when it is given a new one. Tasks are rows in `acs_tasks`; publishing a
  device id on Redis `acs:wake` sends it a Connection Request, only to an IP
  inside the allowed CIDRs. Sessions live in memory: run one instance.
  The ACS pages live at `/acs` in the api and frontend; their summon, refresh,
  reboot and WiFi/PPPoE changes queue `acs_tasks` rows and publish on
  `acs:wake`, so the api never speaks CWMP itself. A `set` task's secret
  values are encrypted in its payload and decrypted only by acsd.

- `cmd/wa/main.go` — holds every CS WhatsApp session. Voice calls
  (`internal/wa/calls`, on the unofficial `whatsmeow-voip`) ring the CS
  browsers only for the numbers whose labels are listed in `WA_CALL_ACCOUNTS`
  (empty: off, calls stay on the phone; a call nobody answers in 45 s is
  declined). Every call, in and out, is a `cs_calls` row the wa process writes
  as it moves (the CS Inbox "Panggilan" tab, `GET /api/v1/cs/calls`); a CS
  dials out with `POST /api/v1/cs/calls`, which picks the call id and claims
  it before the wa process rings the customer. The first CS to answer claims
  it in Redis (`cs:call:<id>:owner`);
  audio is 60 ms s16le 16 kHz frames over a WebSocket
  (`/api/v1/cs/calls/:id/audio`, its own nginx block for the upgrade) and Redis
  pub/sub between api and wa. That package needs cgo and libopus, so only
  `Dockerfile.wa` builds with cgo and the api must never import it; the
  shared wire contract lives in `internal/wa/call_contract.go`. The browser
  side needs Chrome or Edge (16 kHz AudioContext; Firefox refuses it).

**CI workflow:** `.github/workflows/ci.yml`
- Backend: tests, race detector, coverage, `go vet`, `gofmt`, `go mod verify`, and API/worker builds
- Frontend: Vitest, ESLint, Prettier check, and production build
- Security: Trivy filesystem scan

### Tool Versions

- Go 1.26.x (floor set by `golang.org/x/crypto` v0.56.0, which carries the
  SSH DoS fixes; the three Dockerfiles and CI must move together with go.mod,
  or the image build fails on `go mod download` while a local build on a newer
  toolchain still passes)
- Node.js 24
- PostgreSQL 15 / TimescaleDB in production Compose
- Redis 7

### Frontend (React + TypeScript)

**Working directory:** `frontend/`

**Development server:**
```bash
cd frontend
npm run dev
```

**Build:**
```bash
cd frontend
npm run build
```

**Tests:**
```bash
cd frontend
npm test -- --run           # Run tests (bare `npm test` is vitest in watch mode)
npm run test:ui       # Tests with UI
```

**Linting & Formatting:**
```bash
cd frontend
npm run lint
npm run format
```

### Git Hooks

Run once per clone (hooks live in `.git/hooks/`, which git does not track):
```bash
./scripts/install-hooks.sh
```

This installs a `pre-commit` hook that runs prettier over staged
`frontend/src/**` files, so the CI formatting gate cannot fail on drift that was
avoidable locally. Set `SKIP_FORMAT_HOOK=1` to bypass it for one commit.

Husky is deliberately not used: it works by setting `core.hooksPath`, which stops
`.git/hooks/` from running and would silently disable the graphify hooks
installed there.

### Infrastructure

**Start development dependencies (PostgreSQL + Redis):**
```bash
docker-compose -f docker-compose.dev.yml up -d
```

**Start full stack (production-like):**
```bash
docker-compose up -d
```

**Health check:**
```bash
curl http://localhost:8080/health
```

**Development configuration:** `docker-compose.dev.yml` exposes PostgreSQL on
host port `5437`, while PostgreSQL uses port `5432` inside the Docker network.
When running the API directly on the host, use `DB_HOST=localhost` and
`DB_PORT=5437`; when running it in a container, use `DB_HOST=postgres` and
`DB_PORT=5432`. Development Redis uses the password `dev-password`.

**VPN WireGuard:** `wg0` lives inside the `api` container, not on the host, and
`cap_add: NET_ADMIN` is the whole of what it needs. No `/dev/net/tun` device is
mapped and none is wanted: that is what a userspace WireGuard needs, while this
drives the kernel module over netlink (`vishvananda/netlink` creates the link,
`wgctrl` fills in the keys and peers). There is no `wg` binary on the host or in
the container, so `sudo wg show` on the VPS finds nothing — read the peers
through the VPN page or `/api/v1/wireguard/peers` instead.

The one part that is the host's: the `wireguard` kernel module must be loaded
there, because a container cannot load it. A kernel upgrade that leaves the
module unavailable stops `wg0` from being created with no code having changed,
which is why the Jenkins Preflight stage checks for it.

`worker` and `trapd` both share this network namespace via
`network_mode: service:api`, so they hold `api`'s interfaces and port bindings:
recreating `api` while they run fails, and stopping them first is what the
deploy order in `Jenkinsfile` is about. At boot Docker restarts containers
without honouring `depends_on`, and a `worker` or `trapd` restarted while `api`
is itself restarting cannot join its namespace and is never retried — after the
reboot of 2026-09-12 that left polling and traps down for two days. That is why
`database.Connect` waits up to two minutes for Postgres instead of exiting on the
first refusal. Port UDP 51820 must be opened in the VPS
provider's firewall, because the site initiating the connection won't be able to
handshake without it.

## Architecture

### Backend Structure (Go)

The backend uses a **layered architecture** with clear separation of concerns:

**`cmd/api/`** - Application entry point. Initializes config, database, Redis, logger, and starts HTTP server.

**`internal/api/`** - HTTP layer
- `router.go` sets up Gin routes with middleware (auth, RBAC, rate limiting, CORS)
- `*_handler.go` files handle HTTP requests/responses
- `dto.go` defines request/response data transfer objects
- Handlers call services, never access database directly

**`internal/services/`** - Business logic layer
- One service per domain entity (UserService, SiteService, OLTService, AuditService, OLTValidatorService)
- Services contain all business rules and validations
- Services directly use GORM to query the database
- Password encryption happens in UserService
- OLT credential encryption happens in OLTService
- OLT creation includes real-time validation (Ping, SSH/Telnet, SNMP connectivity tests)
- OLTValidatorService performs network connectivity validation with strict timeouts (Ping: 2s, SSH/Telnet: 2s, SNMP: 1s)

**`internal/models/`** - GORM models
- Database schema definitions
- **Important:** Foreign key relationship fields (e.g., `Site *Site`, `OLT *OLT`) have been removed to avoid preload issues
- Only foreign key IDs (e.g., `SiteID uuid.UUID`) are kept
- To get related data, query manually using the foreign key ID
- `models.go` defines model metadata; versioned SQL migrations live in `backend/migrations/`

**`backend/migrations/`** - Versioned SQL schema migrations
- Add schema changes as numbered `.up.sql`/`.down.sql` files
- The API applies pending migrations during startup; do not rely on `AutoMigrate` for new schema changes

**`internal/auth/`** - Session management with Redis

**`internal/middleware/`** - HTTP middleware
- `AuthMiddleware` - validates session, sets user in context
- `RequireRole` - RBAC enforcement (Admin, Technician, Viewer)
- Rate limiting

**`internal/config/`** - Configuration via Viper (reads from `.env`)

**`internal/database/`** - GORM database connection setup

**`internal/logger/`** - Structured logging with zap

**`internal/utils/`** - Encryption helpers (AES-256-GCM for OLT credentials)

**`internal/connectivity/`** - Network connectivity testing
- Ping, SSH, Telnet, SNMP connectivity tests
- Used by OLTValidatorService for OLT validation
- All operations have strict timeouts to prevent blocking

### Frontend Structure (React + TypeScript)

The frontend follows **Clean Architecture** principles:

**`src/domain/`** - Core business entities and repository interfaces (pure TypeScript, no framework dependencies)

**`src/application/`** - Application logic
- `stores/` - Zustand stores for global state (auth state)
- `hooks/` - React Query hooks for auth, sites, OLTs, users, ONTs, ONT events, OLT statistics/polling, provisioning, config templates, unconfigured ONUs, and health checks

**`src/infrastructure/`** - External implementations
- `repositories/` - API repository implementations (AuthRepository, SiteRepository, UserRepository, OLTRepository)
- `http/` - Axios client setup with humps for snake_case ↔ camelCase conversion

**`src/presentation/`** - UI components
- `pages/` - Page-level components
- `components/` - Reusable UI components
- Uses Ant Design + Ant Design Pro Components

**`src/shared/`** - Shared utilities
- `config/` - React Query client configuration, environment variables
- `theme/` - Ant Design theme customization

### Key Architectural Patterns

**Backend:**
- No GORM Preload usage - relationships are manual via foreign key IDs
- Services own all business logic, handlers are thin
- Session-based authentication via Redis (HTTP-only cookies)
- Passwords hashed with bcrypt (cost 12)
- OLT credentials encrypted with AES-256-GCM

**Frontend:**
- API responses use snake_case (Go), frontend uses camelCase (humps library handles conversion)
- React Query for server state management
- Zustand for client state (auth)
- Repository pattern abstracts HTTP calls

**Database:**
- PostgreSQL as primary database
- Redis for session storage
- GORM as ORM but without relationship fields to avoid cascade issues

## Common Patterns

### Adding a New API Endpoint

1. Add DTO in `backend/internal/api/dto.go`
2. Add handler method in `backend/internal/api/*_handler.go`
3. Add service method in `backend/internal/services/*_service.go`
4. Register route in `backend/internal/api/router.go` with appropriate middleware
5. Add test in `backend/internal/api/*_handler_test.go`

### Adding a New Model

1. Define struct in `backend/internal/models/`
2. Add to `AutoMigrate()` in `backend/internal/models/models.go`
3. **Do not add** GORM relationship fields (e.g., `Site *Site`) - only IDs
4. Add `BeforeCreate` hook if using UUID primary keys
5. Add `TableName()` method for table name customization

### Frontend Data Fetching

Use React Query hooks from `src/application/hooks/`:
- `useAuth()` - current user, login, logout
- `useSites()` - sites CRUD
- `useOlts()` - OLTs CRUD
- `useUsers()` - users CRUD

## Testing Notes

- Backend tests use in-memory SQLite database
- Tests are isolated - each test gets a fresh database
- Frontend tests use Vitest + Testing Library
- Mock API calls in frontend tests

**CRITICAL: All Tests Must Pass Before Committing**

Before any commit or deployment, ensure ALL tests are green:

### Backend Testing Requirements
```bash
cd backend

# All tests must pass
go test ./... -v

# Run with race detector (CI requirement)
go test ./... -v -race

# Check test coverage (aim for >80%)
go test ./... -cover -coverprofile=coverage.out

# Run linter (local gate; CI runs `go vet`, `gofmt -s`, and `go mod verify` instead)
golangci-lint run
```

### Frontend Testing Requirements
```bash
cd frontend

# All tests must pass (bare `npm test` is vitest in watch mode)
npm test -- --run

# Build must succeed (catches TypeScript errors)
npm run build

# Linting must pass (zero errors)
npm run lint

# Code formatting check (same gate as CI; `npm run format` rewrites files)
npm run format:check
```

### Pre-Commit Checklist
- [ ] All backend tests pass (`go test ./...`)
- [ ] All frontend tests pass (`npm test -- --run`)
- [ ] No linting errors (`npm run lint`, `golangci-lint run` — local-only; CI runs `go vet`, `gofmt -s`, `go mod verify` instead)
- [ ] Code properly formatted (`npm run format:check`)
- [ ] Go code is gofmt-clean and modules verified (`gofmt -s -l .` empty, `go mod verify`)
- [ ] Build succeeds (`npm run build`, `go build`)
- [ ] No race conditions (`go test -race`)
- [ ] Test coverage maintained (≥50% globally; network-bound/auth/cmd packages excluded from baseline)

### CI/CD Testing
All jobs in `.github/workflows/ci.yml` MUST pass:
- Backend tests, race detector, coverage, lint checks, and API/worker builds
- Frontend tests, lint, format check, and build
- Trivy security scan

`.github/workflows/code-quality.yml` is deprecated and only redirects to the
main CI workflow.

**If CI fails, fix immediately before merging.**

## Code Quality Standards

**IMPORTANT: Prevent Code Smell and God Objects**

### File Size Limits
- **Maximum lines per file: 300-350 lines**
- Files exceeding 350 lines must be refactored into smaller modules
- Test files should be split by functionality (e.g., `handler_create_test.go`, `handler_update_test.go`)

### Anti-Patterns to Avoid
1. **God Objects** - Classes/structs with too many responsibilities
   - Split into focused, single-responsibility modules
   - Example: Split large handlers into separate files by operation (CRUD)

2. **Code Duplication**
   - Extract common test setup into helper functions
   - Use table-driven tests for similar test cases
   - Create reusable test fixtures

3. **Long Functions**
   - Maximum 50 lines per function
   - Extract helper functions for complex logic
   - Use meaningful function names that describe intent

4. **Deep Nesting**
   - Maximum 3 levels of indentation
   - Use early returns to reduce nesting
   - Extract nested logic into separate functions

5. **Magic Numbers/Strings**
   - Define constants for all magic values
   - Use enums/constants instead of raw strings

**Exemption: network-bound SNMP/Telnet code.** Functions that construct
`&gosnmp.GoSNMP{}` or dial directly (`snmp_client.go`, `snmp_walks.go`,
`snmp_metrics_walk.go`, `telnet.go`) are exempt from the line limits. They
cannot be unit tested without an interface refactor, a fake SNMP responder, or
real hardware, so splitting them would be verified by `go build` and review
alone. Restructuring untestable code to satisfy a line count is risk without
payoff. Code that only *calls* `connectivity` is not exempt.

**Exemption: test files.** Test files may exceed 350 lines when the excess is
individual test cases (one test function per behaviour, table-driven where
applicable). Split a test file only when it covers multiple behaviours that
belong in separate files (e.g., `handler_create_test.go` vs
`handler_update_test.go`); do not split merely to satisfy the line count. Test
volume is a consequence of coverage, not a code smell.

**Exemption: entry points.** `main()` functions in `cmd/` are exempt from the
50-line function limit. Wiring (config, logger, DB, HTTP server) is linear
setup; forcing it into helpers scatters initialization order and makes
startup harder to follow. Extract helpers only for reusable logic, not to
game the line count.

### Coverage Targets

- **Global: ≥50%** of statements, measured with `go test ./... -coverprofile`
- **Excluded from the baseline** (network-bound or infrastructure-dependent):
  `internal/connectivity` (SNMP/Telnet devices), `internal/auth` (Redis
  sessions), `cmd/*` (entry-point wiring)
- The excluded packages are measured separately and reported, not silently
  dropped: connectivity and auth deserve integration tests against real
  Redis/devices, which is future investment beyond this compliance work
- Do not pad coverage with trivial getter/setter tests to hit the number; a
  test that asserts nothing is worse than an uncovered line

### Refactoring Guidelines
When a file exceeds 300 lines:
- **Test files**: Split by test type (create, update, delete, list, errors)
- **Handlers**: Split by HTTP method or resource operation
- **Services**: Split by business domain or use case
- **Components**: Split by feature or extract sub-components

### Code Review Checklist
Before committing, verify:
- [ ] No file exceeds 350 lines
- [ ] No function exceeds 50 lines
- [ ] No code duplication
- [ ] All magic values are constants
- [ ] Maximum 3 levels of nesting
- [ ] Single responsibility per file/function
- [ ] All tests pass (backend + frontend)
- [ ] No linting errors
- [ ] Code properly formatted
- [ ] Build succeeds without errors
- [ ] No race conditions detected

## AI-Generated Code Standards

**IMPORTANT: No AI Slop. Solve the problem that was asked, nothing more.**

These rules exist because AI-generated code tends to pass every check above while still
being bloated, over-abstracted, and full of noise. Volume is not value.

### Scope Discipline
- Implement **only** what was requested. No extra features, endpoints, config options,
  or "while I was in there" changes.
- A bug fix fixes the bug. Do **not** refactor surrounding code, rename variables, or
  reformat untouched lines in the same change.
- No speculative abstraction. Do not add interfaces, wrappers, factories, or generic
  helpers for a single caller "in case we need it later". Add them when the second
  caller actually exists.
- No defensive code for impossible states. Validate real inputs (user input, network,
  DB); do not nil-check values the compiler already guarantees.

### Comments
- Comments explain **why**, never **what**. If the code needs a comment to say what it
  does, rename it instead.
- Banned: restating the line below (`// increment counter`), section banners
  (`// ===== HANDLERS =====`), narration of obvious steps (`// Step 1: get the user`).
- Keep: non-obvious constraints, ZTE OLT quirks, timeout rationale, links to issues,
  and explanations of why a simpler approach does not work.
- Go doc comments on exported identifiers are required and are not "noise" - keep them
  short and factual.

### No Leftovers
- No dead code, commented-out blocks, unused imports/variables, or unreachable branches.
- No `TODO`, `FIXME`, or placeholder stubs left behind. Either implement it, or state it
  in the PR description as explicitly out of scope.
- No debug output shipped: no stray `fmt.Println`, `console.log`, or `.only()` /
  `t.Skip()` left in tests.
- Delete replaced code. Do not keep the old version alongside the new one.

### Follow What Exists
- Use the libraries, patterns, and naming already in the repo. Do not introduce a new
  dependency, HTTP client, state manager, or test helper when an existing one works.
- Match the surrounding file's style before applying any general "best practice".
- New dependencies require explicit approval and a pinned version.

### Tests, Not Test Theatre
- Tests must assert real behaviour. No tests that only check a mock was called, assert
  `err == nil` and nothing else, or restate the implementation.
- Do not pad coverage with trivial getter/setter tests to hit the 80% number.
- Every bug fix gets a test that fails before the fix and passes after.

### Documentation & Reporting
- Do **not** create new `.md` files (README, SUMMARY, CHANGELOG, MIGRATION_NOTES, etc.)
  unless explicitly requested. Update existing docs instead.
- Do not generate progress-report or hand-off documents as a side effect of finishing work.
- Keep completion summaries to a few sentences: what changed, what was verified, what
  is still open. No emoji headers, no celebration, no restating the whole diff.

### AI Slop Review Checklist
Before committing, verify:
- [ ] Nothing added beyond the stated scope
- [ ] No speculative abstractions or single-use indirection
- [ ] Every comment explains why, not what
- [ ] No dead code, commented-out blocks, or leftover `TODO`s
- [ ] No debug logging or skipped/focused tests
- [ ] No new dependencies or patterns without a reason
- [ ] Tests assert behaviour, not mock bookkeeping
- [ ] No unrequested markdown files created

## Default Credentials

- Username: `admin`
- Password: `admin123`

## Security Notes

- Never commit `.env` file
- OLT credentials are encrypted at rest
- Session tokens are HTTP-only cookies
- All protected routes require authentication
- RBAC enforced via middleware

## Environment Variables

See `.env.example` for required variables. Key ones:
- `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` - PostgreSQL connection
- `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD` - Redis connection
- `ENCRYPTION_KEY` - 32-byte key for OLT credential encryption
- `SESSION_SECRET` - Secret for session signing

## CI/CD Pipeline

### GitHub Actions Workflows

**CI/CD Pipeline** (`.github/workflows/ci.yml`)
- Runs on push/PR to `main` or `develop`
- Detects backend/frontend changes before running relevant jobs
- Backend tests use the race detector and coverage; lint checks use `go vet`, `gofmt -s`, and `go mod verify`
- Frontend runs Vitest, ESLint, Prettier format checks, and a production build
- Security scanning uses Trivy and uploads results to GitHub Security
- Builds the backend/worker/wa images on pushes to `main` as a check, without pushing them anywhere

**Code Quality** (`.github/workflows/code-quality.yml`)
- Deprecated redirect workflow; security scanning now runs in `ci.yml`

### Deployment

Deployment is manual, run over SSH on the VPS the stack itself runs on, so it
builds in place and no registry sits in the path. The tikman Jenkins job was
deleted; Jenkins still runs on that host for other projects, but nothing there
deploys this one. GitHub Actions does not deploy either — `ci.yml` only tests,
lints and builds images it throws away.

```
cd /opt/tikman/src && for i in 1 2 3; do
  sudo -u radpro git pull --ff-only origin main && break; sleep 10; done
git log --oneline -1   # must be the commit you pushed; if not, stop here
sudo docker compose --env-file /opt/tikman/.env \
  -f docker-compose.yml -f docker-compose.vps.yml stop worker trapd
sudo docker compose --env-file /opt/tikman/.env \
  -f docker-compose.yml -f docker-compose.vps.yml up -d --build --remove-orphans
```

The VPS's HTTPS to GitHub drops now and then: on 2026-10-13 one pull timed
out connecting after 130 s and another lost its TLS session mid-transfer,
while everything else on the host, and the next try, worked. Hence the
retry, and the check: a failed pull leaves the old checkout, and the
`up --build` after it would rebuild the old code and look like a deploy.

Git runs as `radpro`; a fetch that cannot write objects is sudo-poisoned
ownership, not a full disk. The compose commands need `sudo` because
`/opt/tikman/.env` is `jenkins:jenkins` mode `600` — deliberately unreadable by
the deploy SSH user, and never in the repository. `worker` and `trapd` stop
first because they share `api`'s network namespace and recreating `api` under
them fails.

`flowd` comes along with `up -d --build`. It does not share `api`'s namespace,
so it can be recreated alone with `up -d --no-deps --force-recreate flowd`.
Follow that with `up -d --no-deps flowd-conntrack`. The recreate leaves a
stale conntrack entry that sends the routers' IPFIX through docker-proxy, and
flowd then drops every packet as an unknown source. The one-shot deletes that
entry; a plain `up -d` runs it on its own. flowd shows in `docker ps` as
`tikman-flowd`. Its `2055/udp` must be open in the VPS
provider's firewall, ideally only to the border routers. It asks for a
large UDP receive buffer and logs the size the kernel granted at startup; raise
`net.core.rmem_max` on the host if the log says it was clamped.

**Check before deploying:** the `wireguard` kernel module is loaded on the host,
and `/opt/tikman/.env` is readable under sudo. A kernel upgrade that leaves the
module unavailable stops `wg0` from being created with no code having changed.

**Check after:** a build that predates a module leaves its menu rendering while
every call behind it 404s, so assert the surfaces are really there.

```
docker exec tikman-api wget -qO- http://localhost:8080/health
```

Routes should answer **401** — present and auth-gated — not 404. Check
`/api/v1/mapping/nodes`, `/api/v1/wireguard/server`, `/api/v1/cs/conversations`
and `/api/v1/routers/x/flows/status` at least.

Two things that read as a broken deploy and are not:

- **Port 8080 on the host is Jenkins**, not the API. `curl localhost:8080/health`
  returns Jenkins' 302 and every route 404s. The API publishes only `51820/udp`;
  its HTTP is reached from inside the container or through the frontend.
- **The api container's `ip` is BusyBox** and rejects `-br`, so `ip -br addr show wg0`
  prints a usage error that looks like a missing tunnel. Use `ip addr show wg0`.

Workers run scaled as `src-worker-N`, not `tikman-worker`, so a `docker ps | grep
tikman` makes polling look dead when it is fine.

A migration that fails aborts startup by design (`log.Fatal`), so a release
carrying a destructive migration deserves a dump of what it drops first.

CI no longer pushes images to GHCR (stopped 2026-10-17: nothing pulled them and
the repository is public). There was once a
`.github/workflows/deploy.yml` that pulled them; it was removed because it had
never run, had no secrets configured, and described a host layout that does not
exist — the wrong directory, Compose v1, no VPS override and no env file, so
triggering it would have published ports to the internet and started the stack
with an empty environment.

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
