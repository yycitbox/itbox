# Antivirus Stage 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An optional Antivirus module that scans every file saved to the file share, quarantines what it finds and alerts the admin.

**Architecture:** `modules/antivirus` runs ClamAV (`engine`) and our Go service (`app`). The patched WebDAV server sends each upload to `app` before the file gets a name. A 10-minute catch-up sweep scans whatever was missed.

**Tech Stack:** Go 1.26, pgx v5, Postgres 16, ClamAV 1.5.5, Vue 3, Docker Compose.

**Spec:** `docs/superpowers/specs/2027-01-01-antivirus-design.md`

## Global Constraints

- Branch `antivirus`. Commits under Majid's name only: no `Co-Authored-By` or Claude trailers. No push, tag or module publish.
- Module id `antivirus`, category `security`, version `1.0.0`, requires `fileshare-webdav`.
- Engine image: `clamav/clamav@sha256:e5e9d956ed5e67841bb82c082f65ffd0057b15d70cbcf3a4524ce2f2ce8fd72e  # 1.5.5-debian`. clamd is never on `edge`.
- Memory: engine `3g`, app `256m`, `needs_memory_mb: 3072`, `strict_memory: true`.
- Size limit 200 MB (`200 << 20`). Upload scan timeout 60 s. Sweep every 10 minutes.
- Quarantine: 2 GB total (oldest removed first), files mode 0600, kept 30 days. Events kept one year.
- Alerts: engine unavailable 15 minutes; definitions older than 3 days.
- Fail open: a scanner fault never stops a file being saved.
- Nothing about a file leaves the server. Never write the words "ransomware protection".
- Blocked message, exactly: `Blocked: this file contains a virus (<threat>).`
- Go tests that need a database use `TEST_DATABASE_URL`, set up as in `modules/email/service/internal/app/app_test.go`. Do not put the real EICAR string in the repository.

## Review Focus

1. The engine refuses one particular file (too large inside, corrupt): the sweep still finishes and moves its mark (Task 4).
2. Names with spaces, `%`, `#`, Persian letters: the path arrives and restores unchanged (Tasks 3, 8).
3. A symlink in the share pointing outside it: never followed by sweep or restore (Tasks 3, 4).
4. A file changed between its scan and its removal: the new content is not deleted (Task 4).
5. Database restored without the quarantine volume: the list loads, Delete works, Restore says the copy is gone (Task 6).

## Files

| Path | Responsibility |
|---|---|
| `backend/internal/modules/{manifest,fit,lifecycle}.go` | strict memory check; protect volumes in use |
| `modules/antivirus/{manifest,docker-compose}.yaml` | the module |
| `modules/antivirus/service/internal/clamd` | talk to the engine |
| `…/internal/store` | quarantine, allowed hashes, events |
| `…/internal/scan` | `POST /scan` |
| `…/internal/sweep` | catch-up sweep |
| `…/internal/watch` | engine and definition health, alerts, purge |
| `…/internal/api` | admin API |
| `modules/fileshare-webdav/service/scan.go` | scan an upload before it is published |
| `backend/internal/webdavfs`, `backend/internal/api/files.go` | tell the user why an upload was refused |
| `frontend/src/{views/Antivirus.vue,stores/antivirus.ts}` | admin page |

Deviations from the spec, to record in it (Task 9): restore never overwrites an existing file; the catch-up mark starts at install, so older files wait for the stage 2 full scan; the mirror address is an install setting.

---

### Task 1: Platform support

**Files:** Modify `backend/internal/modules/manifest.go`, `fit.go`, `lifecycle.go`; test `fit_test.go`, new `dependents_test.go`.

**Produces:** manifest fields `StrictMemory bool` (`strict_memory`) and `UsesVolumes []string` (`uses_volumes`).

- [ ] **Step 1: Failing tests**

```go
func TestStrictMemoryBlocksBelowTheFullFigure(t *testing.T) {
	f := strict(judge("Antivirus", 3<<30, 1024*mb, 2<<30, 20<<30, true, true), "Antivirus", 2<<30, true)
	if f.Level != FitBlock || !strings.Contains(f.Message, "2.0 GB free") {
		t.Errorf("got %+v", f)
	}
}

func TestVolumeUser(t *testing.T) {
	av := &Manifest{ID: "antivirus", Name: "Antivirus", UsesVolumes: []string{"fileshare-webdav"}}
	if got := volumeUser("fileshare-webdav", []*Manifest{av}); got != "Antivirus" {
		t.Errorf("got %q", got)
	}
	if got := volumeUser("wiki", []*Manifest{av}); got != "" {
		t.Errorf("got %q", got)
	}
}
```

- [ ] **Step 2:** `cd backend && go test ./internal/modules -run 'Strict|VolumeUser'` fails: undefined.
- [ ] **Step 3:** Implement `strict(f Fit, name string, availMem int64, haveMem bool) Fit` (block whenever `availMem < needs`, same wording as `judge`'s block message) and call it from `CheckFit` when `m.StrictMemory`. Implement `volumeUser(moduleID string, installed []*Manifest) string`; `Uninstall` returns `Remove <name> first.` when it is not empty.
- [ ] **Step 4:** `go test ./internal/modules` passes.
- [ ] **Step 5:** Commit `modules: strict memory check, and keep volumes another module uses`.

### Task 2: Service skeleton and engine client

**Files:** Create under `modules/antivirus/service/`: `go.mod` (`it-platform/antivirus`), `internal/dbx/{dbx.go,systemlog.go,migrations/0001_antivirus.sql}`, `internal/clamd/{clamd.go,clamd_test.go,fake.go}`. Copy `dbx.go` and `systemlog.go` from the email module.

**Produces:**
```go
var ErrUnavailable error // cannot connect, timed out, connection lost
var ErrRejected error    // the engine answered ERROR for this input
type Version struct{ Engine string; Definitions time.Time }
type Engine interface {
	Scan(ctx context.Context, r io.Reader) (threat string, err error) // "" = clean
	Version(ctx context.Context) (Version, error)
}
func New(addr string) Engine
func Fake(t testing.TB) (addr string) // answers FOUND "Test.Virus" if the body contains "TEST-VIRUS", ERROR if "TEST-REJECT"
```

Tables (all prefixed `av_`):
- `av_quarantine`: id bigserial, sha256, threat, source (`upload`|`sweep`), path, username, size bigint, file, created_at
- `av_events`: id bigserial, at, kind, path, username, threat, detail
- `av_allowed`: sha256 primary key, added_by, added_at
- `av_settings`: key primary key, value

- [ ] **Step 1: Failing tests** in `clamd_test.go`: clean body gives `""`, nil; `TEST-VIRUS` gives `"Test.Virus"`; `TEST-REJECT` gives `errors.Is(err, ErrRejected)`; a closed port gives `ErrUnavailable`; `Version` parses `ClamAV 1.5.5/27700/Fri Jan  1 08:00:00 2027` into engine `1.5.5` and that date.
- [ ] **Step 2:** `go test ./internal/clamd` fails.
- [ ] **Step 3:** Implement. Protocol: `zINSTREAM\0`, then chunks each preceded by a 4-byte big-endian length, then a zero length; replies `stream: OK`, `stream: <name> FOUND`, `… ERROR`. Version is `zVERSION\0`. Date layout `Mon Jan _2 15:04:05 2006`.
- [ ] **Step 4:** Tests pass. **Step 5:** Commit `antivirus: engine client and tables`.

### Task 3: Quarantine and the scan API

**Files:** Create `internal/store/{store.go,store_test.go}`, `internal/scan/{scan.go,scan_test.go}`.

**Consumes:** `clamd.Engine`, `clamd.Fake`.

**Produces:**
```go
// store
type Item struct{ ID int64; SHA256, Threat, Source, Path, User, File string; Size int64; At time.Time }
type Event struct{ ID int64; At time.Time; Kind, Path, User, Threat, Detail string }
type Store struct{ DB *pgxpool.Pool; Dir string; Notify func(text string) }
func (s *Store) Keep(ctx context.Context, it Item, tmp string) error // moves tmp in, records the event, notifies, trims to 2 GB
func (s *Store) List(ctx context.Context) ([]Item, error)
func (s *Store) Delete(ctx context.Context, id int64, who string) error
func (s *Store) Restore(ctx context.Context, id int64, share *os.Root, who string) error
var ErrExists, ErrGone error
func (s *Store) Allowed(ctx context.Context, sha256 string) (bool, error)
func (s *Store) Record(ctx context.Context, e Event) error
func (s *Store) Events(ctx context.Context) ([]Event, error) // newest 500
func (s *Store) Purge(ctx context.Context, now time.Time) error
// scan
type Verdict struct{ Verdict, Threat, Reason string } // json: verdict, threat, reason
type Scanner struct{ Engine clamd.Engine; Store *store.Store; Spool string; Limit int64 }
func (s *Scanner) Check(ctx context.Context, src Source, r io.Reader) Verdict
type Source struct{ Kind, Path, User string }
func (s *Scanner) Handler() http.HandlerFunc
```

`POST /scan`: body is the file; headers `X-Scan-Source`, `X-Scan-Path`, `X-Scan-User` (the last two `url.PathEscape`d). Reply is `Verdict` with `verdict` = `clean`, `infected` or `unscanned`.

- [ ] **Step 1: Failing tests**
  - `TestCleanLeavesNothing`: verdict `clean`, spool and quarantine empty.
  - `TestInfectedIsKept`: verdict `infected`, one item with the right SHA-256 and mode 0600, one `infected` event, `Notify` called once.
  - `TestAllowedHashIsClean`.
  - `TestEngineDownIsUnscanned`, and the same for a spool directory that cannot be written: never `clean`, never `infected`.
  - `TestOverLimitIsUnscanned` (`Limit: 8`).
  - `TestHeadersRoundTrip`: path `/alice/گزارش 100% #2.txt` is stored unchanged.
  - `TestRestore`: writes the bytes, creates missing folders, adds the hash to `av_allowed`, removes the item; an existing file gives `ErrExists` and is unchanged; a missing quarantine file gives `ErrGone`; a symlinked parent that leaves the root fails.
  - `TestTrimAndPurge`: oldest item goes past the size cap; items older than 30 days and events older than a year go.
- [ ] **Step 2:** `TEST_DATABASE_URL=… go test ./internal/store ./internal/scan` fails.
- [ ] **Step 3:** Implement. Tee the body into a spool file under `Dir` while scanning, so an infected copy exists without reading twice; hash in the same pass. All writes into the share go through `os.Root` with `O_EXCL`. Allow 4 scans at once.
- [ ] **Step 4:** Tests pass. **Step 5:** Commit `antivirus: quarantine and scan API`.

### Task 4: Catch-up sweep

**Files:** Create `internal/sweep/{sweep.go,sweep_test.go}`.

**Consumes:** `scan.Scanner.Check`, `store.Store`.

**Produces:** `type Sweeper struct{ Share *os.Root; Scanner *scan.Scanner; Store *store.Store }`, `func (s *Sweeper) Once(ctx context.Context) error`, `func (s *Sweeper) Run(ctx context.Context)`.

- [ ] **Step 1: Failing tests**
  - first call stores the mark (key `sweep_mark`) and scans nothing;
  - a file added after it, including under `.trash`, is scanned; an infected one leaves the share and enters quarantine with source `sweep`;
  - engine down: returns an error and the mark does not move;
  - `TEST-REJECT` file: a `skipped` event, the others are still scanned, the mark moves;
  - a file over `Limit`: one `skipped` event, not repeated by the next sweep;
  - symlinks and names starting `.itbox-` are ignored;
  - a file rewritten between scan and removal stays in the share.
- [ ] **Step 2:** `go test ./internal/sweep` fails.
- [ ] **Step 3:** Implement. "Changed" means `Stat_t.Ctim` after mark minus one minute. Before removing, compare size and mtime with what was scanned. The new mark is the sweep's start time. One sweep at a time. `Scanner.Check` must let the sweep tell `ErrUnavailable` from `ErrRejected`: set `Reason` to `unavailable` or `rejected`.
- [ ] **Step 4:** Tests pass. **Step 5:** Commit `antivirus: catch-up sweep`.

### Task 5: Health and alerts

**Files:** Create `internal/watch/{watch.go,watch_test.go}`.

**Consumes:** `clamd.Engine.Version`, `store.Store`.

**Produces:**
```go
type Status struct{ State, Engine string; Definitions time.Time } // State: "working" | "starting" | "down"
type Watcher struct{ Engine clamd.Engine; Store *store.Store; Now func() time.Time; Alert func(text string) }
func (w *Watcher) Tick(ctx context.Context)
func (w *Watcher) Status() Status
func Webhook(db *pgxpool.Pool) func(text string)
```

`starting` is no answer yet since the service started, for up to 15 minutes.

- [ ] **Step 1: Failing tests** with a stub engine and clock: no alert at 14 minutes down, one at 15, none at 30; one `engine_up` event on recovery; definitions 73 hours old alert once per day; `Webhook` posts `{"text":…,"content":…}` and does nothing when no address is set.
- [ ] **Step 2:** Fails. **Step 3:** Implement; `Webhook` follows `postWebhook` in `modules/network-devices/service/internal/api/sync.go`, prefix `[antivirus] `. `Tick` also calls `Store.Purge` once a day.
- [ ] **Step 4:** Tests pass. **Step 5:** Commit `antivirus: engine and definition alerts`.

### Task 6: Admin API and `main.go`

**Files:** Create `internal/api/{api.go,api_test.go}`, `internal/auth/auth.go` (only `ValidateAdminSession` from the email module), `main.go`.

**Produces:**

| Route | Reply |
|---|---|
| `GET /api/antivirus/status` | `{"state","engine","definitions"}` |
| `GET /api/antivirus/quarantine` | `{"items":[{"id","threat","source","path","user","size","at"}]}` |
| `POST /api/antivirus/quarantine/{id}/restore` | 204; 409 `A file with that name is already there.`; 410 `The quarantined copy is no longer on this server.` |
| `DELETE /api/antivirus/quarantine/{id}` | 204 |
| `GET /api/antivirus/events` | `{"events":[{"at","kind","path","user","threat","detail"}]}` |
| `POST /scan` | Task 3 |

- [ ] **Step 1: Failing tests:** every `/api/antivirus` route answers 401 without an admin session; a POST without `Content-Type: application/json` gets 415; restore maps `ErrExists` to 409 and `ErrGone` to 410; Delete works for an item whose file is missing.
- [ ] **Step 2:** Fails. **Step 3:** Implement with the same `admin` wrapper shape as `email/internal/app/app.go`. `main.go`: `/share` as the `os.Root`, quarantine in `/quarantine`, engine `engine:3310`, port 8080, `http.NewCrossOriginProtection`, start `Sweeper.Run` and the watcher's one-minute tick. `Store.Notify` writes a system log line (`warn`) and calls `Webhook`, so each detection reaches both.
- [ ] **Step 4:** `go vet ./... && TEST_DATABASE_URL=… go test -race ./...` passes. **Step 5:** Commit `antivirus: admin API`.

### Task 7: Package the module

**Files:** Create `modules/antivirus/manifest.yaml`, `docker-compose.yaml`, `service/Dockerfile` (as email's). Modify `.github/workflows/ci.yml` (matrix), `publish-images.yml` (`{ name: antivirus, dir: modules/antivirus/service, manifest: modules/antivirus/manifest.yaml }`), `scripts/full-restore/modules.py`, `README.md`.

Manifest: as Global Constraints, plus `needs_database: true`, `database: {tables: [av_quarantine, av_events, av_allowed, av_settings], alert_webhook: true}`, `uses_volumes: [fileshare-webdav]`, `needs_disk_mb: 2048`, `start_seconds: 600`, `internal_panel: /antivirus`, `path_routes: [{path: /api/antivirus, service: app, port: 8080}]`, and a `config_schema` field `mirror` (label `Definition mirror (leave empty to use the internet)`). The description says: uses ClamAV (GPLv2), needs about 3 GB of free memory, blocks known malware in files saved to File Share.

Compose: follow `modules/email/docker-compose.yaml` for logging and `edge`. The parts that differ:

```yaml
volumes:
  definitions: {}
  quarantine: {}
  share: {external: true, name: itp-fileshare-webdav_webdav_data}
services:
  engine:
    image: clamav/clamav@sha256:e5e9d956ed5e67841bb82c082f65ffd0057b15d70cbcf3a4524ce2f2ce8fd72e  # 1.5.5-debian
    mem_limit: 3g
    entrypoint: ["/bin/sh", "-c"]
    command:
      - |
        [ -z "$$MIRROR" ] || grep -q '^PrivateMirror ' /etc/clamav/freshclam.conf || echo "PrivateMirror $$MIRROR" >> /etc/clamav/freshclam.conf
        exec /init
    environment:
      MIRROR: ${mirror}
      FRESHCLAM_CHECKS: "12"
      CLAMD_CONF_StreamMaxLength: 200M
      CLAMD_CONF_MaxFileSize: 200M
      CLAMD_CONF_MaxScanSize: 400M
      CLAMD_CONF_ConcurrentDatabaseReload: "no"
    volumes: [definitions:/var/lib/clamav]
    networks: [default]
  app:
    mem_limit: 256m
    volumes: [quarantine:/quarantine, share:/share]
    networks:
      default: {}
      edge: {aliases: [itbox-antivirus]}
```

No database data is lost if the engine is replaced, so no `backup_volumes`. The full-restore entry checks that one `av_allowed` row survives.

- [ ] **Step 1:** Write the files.
- [ ] **Step 2:** `cd backend && go test ./internal/modules ./internal/moduledb` passes.
- [ ] **Step 3:** On the local dev stack, with File Share installed, install Antivirus. Expected: status `running`, `docker logs itp-antivirus-engine-1` shows `socket found`, and `/api/antivirus/status` with the admin cookie says `working`.
- [ ] **Step 4:** Commit `antivirus: offer the module`.

### Task 8: Scan uploads in the file share

**Files:** Create `modules/fileshare-webdav/service/scan.go`, `scan_test.go`. Modify `atomic.go`, `Dockerfile` (copy both new files into `lib/`), `manifest.yaml` (version `1.0.6`).

**Consumes:** `POST http://itbox-antivirus:8080/scan` (Task 3).

**Produces:** `var scanURL string`; `func scanUpload(r *http.Request, f *os.File, size int64, name string) (threat string)`; refused uploads answer `403` with header `X-Itbox-Virus: <threat>`.

- [ ] **Step 1: Failing tests** in `scan_test.go` against an `httptest` server:
  - infected PUT: 403, header set, no file created, and an existing file keeps its old content;
  - clean PUT: 201 and the content is there;
  - server down, 500, bad JSON, or no such host: saved as today;
  - over 200 MB (a sparse file): the server is not called;
  - a client that gives up while the scan runs: nothing is published;
  - the scanner receives the escaped path, the basic-auth user and `upload`;
  - a ranged write sends the whole resulting file.
- [ ] **Step 2:** `docker build modules/fileshare-webdav/service` fails at `go test ./lib`.
- [ ] **Step 3:** Implement. Call it in `replaceFile` after `f.Sync` and `f.Stat`, before the context check; send `io.NewSectionReader(f, 0, size)`. Connect timeout 2 s, total 60 s. Strip non-printing characters from the threat name.
- [ ] **Step 4:** The build passes, including upstream tests.
- [ ] **Step 5:** Commit `fileshare: scan uploads when Antivirus is installed`.

### Task 9: Tell the user why, and the admin page

**Files:** Modify `backend/internal/webdavfs/browse.go` (+ `browse_test.go`), `backend/internal/api/files.go` (+ `files_test.go`), `frontend/src/router/index.ts`, `frontend/src/locales/{en,es,fa,fr}.json`, the spec. Create `frontend/src/stores/antivirus.ts`, `frontend/src/views/Antivirus.vue`, `frontend/tests/unit/antivirus.test.ts`.

**Consumes:** header from Task 8; routes from Task 6.

**Produces:** `type InfectedError struct{ Threat string }` in `webdavfs`.

- [ ] **Step 1: Failing tests:** `Put` against a server answering 403 with the header returns an `InfectedError` with that threat; a 403 without it does not; `writeFileError` answers 422 with `Blocked: this file contains a virus (Test.Virus).`
- [ ] **Step 2:** `cd backend && go test ./internal/webdavfs ./internal/api` fails. **Step 3:** Implement in `Put` and `fileError`. **Step 4:** Passes.
- [ ] **Step 5: Failing frontend test:** the page shows the state and definition date, lists quarantine and events, asks `window.confirm` before Restore and Delete, and shows the server's message when Restore fails.
- [ ] **Step 6:** Build the page like `Devices.vue`: status line, then Quarantine, then Events, refreshed every 30 seconds. Route `/antivirus`. Add `antivirus.*`, `modules.antivirus.{name,description,fields.mirror}` and `modules.category.security` to all four languages.
- [ ] **Step 7:** `cd frontend && npm test && npm run build` passes.
- [ ] **Step 8:** Add the three deviations listed above to the spec. Commit `antivirus: admin page and blocked-upload message`.

### Task 10: Proof on a real install

Use the dev stack (rebuild File Share to 1.0.6). Generate the EICAR file at test time. Record each result in `docs/superpowers/plans/2027-01-01-antivirus-stage-1-results.md`.

- [ ] All tests: backend, both services, frontend.
- [ ] EICAR is refused from a Linux mapped drive, the web file browser and `curl -T`; it appears in quarantine with an alert (point the webhook at a local listener).
- [ ] A ranged write and a zipped EICAR are refused.
- [ ] `docker stop itp-antivirus-engine-1`: a save still works; add EICAR, start the engine, and the next sweep quarantines it. The down alert arrives after 15 minutes.
- [ ] Office: a save that the scanner refuses (infected test document) leaves the original intact and the refused copy in quarantine.
- [ ] Restore puts the file back and it is not caught again.
- [ ] Uninstalling File Share says `Remove Antivirus first.`
- [ ] Memory: `docker stats` idle, during a 200 MB upload and during `docker exec itp-antivirus-engine-1 freshclam`. If the peak is over 3 GB, stop and report before changing limits.
- [ ] Upload time for 1 MB and 200 MB, with and without the module.
- [ ] Commit the results.

**Needs real devices, left open for Majid:** Windows mapped drive and phone.
