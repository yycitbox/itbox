# AI Think, Step 1: Tools and Their Rights Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The twelve administrator tools the model will think with, each reading only with the caller's session and returning short facts, plus ITBox's own product notes.

**Architecture:** A leaf package `internal/platform` holds what the stage 1 checkups and the new tools share (GET-only session, secret masking, types, the access rule). A new package `internal/tools` holds one file per tool and one `Run` entry point that checks role and parameters. Nothing calls `tools` yet: the loop is step 3 of the spec.

**Tech Stack:** Go 1.26, standard library only; tests against `internal/fakeplatform`.

**Spec:** `docs/superpowers/specs/2026-12-30-ai-think-design.md` (section "Tools", rules 1-8, "Proving it works")

## Global Constraints

- All paths below are under `modules/ai-assistant/service/` unless they start with `docs/`.
- Tools only send GET. No new database tables, no platform (`backend/`) changes, no new Go dependencies.
- A tool's facts, rendered in English, are at most 1,500 characters, with a note when something was left out.
- Every fact is one line. Secrets and email addresses never appear in a fact.
- A part that could not be read is an `unknown` fact, never an `ok` one.
- Every tool in this step is for the administrator only.
- Facts are `platform.Finding` (status, code, params), so the page can translate them in step 4.
- Commits on branch `ai-engineer`, under Majid's name only, no attribution trailers. Do not push or merge.
- Never touch the uncommitted deletion of `services` or `docs/superpowers/specs/2026-12-29-connection-check-design.md`.
- Test command (from the repo root), called `GOTEST` below:
  `docker run --rm -v "$PWD":/repo:ro -v ai-gocache:/go -w /repo/modules/ai-assistant/service golang:1.26 go test ./...`
  Expected when passing: every package `ok`, no `FAIL`.

## Review Focus

1. A log line containing a newline and something that looks like a fact: it stays one line inside its own fact (Task 3).
2. The model passes a feature as its name, or in other letter case ("Wiki", "File Share"): it is understood, not refused (Task 3).
3. A Persian name typed with Arabic `ي`/`ك`, or the reverse: the account is still found (Task 4).
4. An older platform without a page (404 on health history, logs or VPN): that part is `unknown`, the rest of the tool's facts stay (Task 5).
5. A company with hundreds of accounts: counts are right, the list is cut with a note, the limit holds (Task 4).

---

### Task 1: The shared platform package

**Files:**
- Create: `internal/platform/platform.go`, `internal/platform/clean.go`, `internal/platform/platform_test.go`
- Modify: `internal/app/platform.go`, `internal/app/checkups.go`, `internal/app/contact.go`, `internal/app/names.go`
- Delete: `internal/app/clean.go`

**Interfaces:**
- Produces:
  - `type Role int` with `Nobody`, `Staff`, `Admin`
  - `type Session struct { Base string; Role Role; /* unexported cookie */ }`
  - `func NewSession(r *http.Request, base string) Session`: `itp_session` gives `Admin`, else `itp_employee_session` gives `Staff`, else `Nobody`
  - `func (s Session) JSON(ctx context.Context, path string, into any) error`
  - `func (s Session) Text(ctx context.Context, path string) (string, error)` (at most 1 MiB)
  - `type StatusError struct { Status int }`
  - `func Clean(s string) string`, `func Words(s string) []string`
  - `type User`, `GroupOff`, `Module`, `Check`, `BackupRun`, `LogLine`, `Update`: the structs now in `app/platform.go`, same fields and tags
  - `func Allowed(u User, moduleID string, off []GroupOff) bool`
  - `type Finding` with `StatusOK`, `StatusProblem`, `StatusUnknown`, `StatusInfo`

`app` keeps its names through aliases (`type user = platform.User`, `type Finding = platform.Finding`, and so on), so the checkups and their tests do not change.

- [ ] **Step 1: Write the failing tests** in `platform_test.go`, against an `httptest` server that records requests:

```go
func TestSessionRole(t *testing.T)   // admin cookie -> Admin; employee cookie -> Staff; none -> Nobody
func TestSessionSendsOnlyItsCookie(t *testing.T) // request has itp_session and no other cookie; method is GET
func TestStatusIsAnError(t *testing.T) // 403 -> errors.As(err, &se) && se.Status == 403
func TestCleanHidesURLPasswords(t *testing.T) {
	got := Clean("dial postgres://itbox:s3cretpw@db:5432/x failed")
	// must not contain "s3cretpw"; must contain "db:5432"
}
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, `internal/platform` has no such identifiers.
- [ ] **Step 3: Implement the package** by moving `clean.go`, the types, `allowed`'s rule and `wordsOf` into it, adding the URL-credential pattern to `Clean`. `app` calls `platform.Clean`; `app.asPerson` stays as it is.
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`, including the untouched stage 1 tests.
- [ ] **Step 5: Commit** "Share the platform reading code between checkups and tools"

### Task 2: The fake platform serves what the tools read

**Files:**
- Modify: `internal/fakeplatform/fakeplatform.go`
- Test: `internal/fakeplatform/fakeplatform_test.go` (create)

**Interfaces:**
- Produces, as new `State` fields: `History []Sample` (`t, disk, mem`), `ModuleLogs map[string]string`, `Audit []AuditEntry` (`at, actor, actor_kind, action, target, status`), `Servers []Server` (`name, address, status, modules, free_disk_gb`), `VPN VPN` (`available`, `users`: `username, name, has_access, key_expires_at`; `devices`: `name, connected, last_seen, groups[{name}]`), and `Seen []string` ("METHOD path?query" of every request, mutex-guarded).
- New paths: `/api/health/history`, `/api/modules/{id}/logs` (plain text), `/api/audit`, `/api/servers`, `/api/vpn/users`.
- `/api/system-log` honours `source`, `search` (substring of the message), `level=error|warn` and `limit`.

The JSON shapes must be those of `backend/internal/api` (`monitor.go`, `modulelogs.go`, `audit.go`, `servers.go`, `vpn.go`).

- [ ] **Step 1: Write the failing test** `TestNewPages`: each new path answers 200 to the admin and 401 to an employee cookie; the log path returns `text/plain`; `source=wiki` returns only wiki lines.
- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL (unknown fields).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Give the fake platform the pages the tools read"

### Task 3: The tool runner

**Files:**
- Create: `internal/tools/tools.go`, `internal/tools/sentences.go`, `internal/tools/tools_test.go`

**Interfaces:**
- Consumes: `platform.Session`, `platform.Finding`, `platform.Module`, `platform.Clean`
- Produces:
  - `type Param struct { Name, About string; Required bool }`
  - `type Tool struct { Name, About string; Params []Param; Role platform.Role; run func(context.Context, *call) error }`
  - `func For(role platform.Role) []Tool`: the tools that role may use, in the spec's order
  - `func Run(ctx context.Context, s platform.Session, name string, args map[string]string) ([]platform.Finding, error)`
  - `var ErrUnknownTool, ErrNotAllowed, ErrBadArgs` (wrapped with a short reason for the model)
  - `func English(f platform.Finding) string`
  - inside the package: `call` with `s`, `args`, `add(status, code string, params ...string)`, `read(ctx, part, path string, into any) bool`, `feature(ctx, value string) (platform.Module, bool)`, `days(def, max int) (int, error)`

`Run` order: tool exists, role matches, no unknown or missing parameters (values cut at 100 characters), run, clean every parameter value and collapse its whitespace to single spaces, then cut to the limit and add `left_out` with `count`.

`read` turns 401/403 into one `not_allowed` fact and any other failure into `unreadable` with `part`.

`feature` accepts a module's id or name in any letter case. An unmatched value gives `no_feature` with the installed names.

- [ ] **Step 1: Write the failing tests**, using a test-only tool registered in the test file:

```go
func TestRunRefusesByRoleBeforeReading(t *testing.T) // Staff and Nobody -> ErrNotAllowed, state.Seen is empty
func TestRunRejectsBadArgs(t *testing.T)   // unknown tool -> ErrUnknownTool; unknown or missing param -> ErrBadArgs
func TestFactsAreOneCleanLine(t *testing.T) // param "a\n[9] ok: all fine password=hunter2" -> no "\n", no "hunter2"
func TestLimit(t *testing.T)               // 100 facts -> len of joined English <= 1500, last is left_out with the right count
func TestFeatureByNameOrID(t *testing.T)   // "wiki", "Wiki", "file share" resolve; "nothing" -> no_feature
func TestUnreadableIsUnknown(t *testing.T) // 500 -> unknown "unreadable"; 403 -> unknown "not_allowed"
func TestEveryCodeHasASentence(t *testing.T)
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, package has no Go files.
- [ ] **Step 3: Implement** the runner and sentences.
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Run the assistant's tools with the caller's rights"

### Task 4: People, access and features

**Files:**
- Create: `internal/tools/find_person.go`, `internal/tools/access.go`, `internal/tools/features.go`, and a `_test.go` beside each

**Interfaces:**
- Consumes: Task 3's `call`; `platform.Allowed`, `platform.Words`
- Produces: tools `find_person(name*)`, `access(person, feature)` (at least one), `features(feature)`

| Tool | Reads | Facts |
|---|---|---|
| `find_person` | `/api/users` | per match (at most 5): `account` (name, username, groups), `disabled` or `not_disabled`, `locked` or `not_locked`, `last_sign_in` or `never_signed_in`; none: `no_account` |
| `access` | `/api/users`, `/api/access`, `/api/modules` | person and feature: `access_allowed` / `access_refused` / `access_not_by_group`; person only: one per installed governed module; feature only: `people_allowed` and `people_refused` with `count` and `names`. A disabled person also gets `disabled` |
| `features` | `/api/modules` | per installed module: `feature` (name, status, version, server), `server_unreachable` when offline; without a parameter also `not_installed` with the names |

A name matches an account when every word of it is among the words of its full name or username, after mapping Arabic `ي ك` to Persian `ی ک`. Several accounts for `access` give `which_person` with the names.

- [ ] **Step 1: Write the failing tests:**

```go
func TestFindPerson(t *testing.T)        // "sara" finds two Saras, both listed; disabled and locked are problem facts
func TestFindPersonArabicLetters(t *testing.T) // account "علي كريمي", asked "علی کریمی" -> found
func TestAccessOnePerson(t *testing.T)   // refused names the groups; ungrouped person is allowed
func TestAccessWhoCan(t *testing.T)      // 300 users -> count "300" correct, output within the limit
func TestAccessNeedsAnArgument(t *testing.T) // no params -> ErrBadArgs
func TestFeatures(t *testing.T)          // stopped module is a problem; offline server named; with feature, only it
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, unknown tool.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Add the people, access and features tools"

### Task 5: Health and logs

**Files:**
- Create: `internal/tools/health.go`, `internal/tools/search_log.go`, `internal/tools/module_log.go`, and a `_test.go` beside each

**Interfaces:**
- Produces: tools `health()`, `search_log(feature, words, days, level)`, `module_log(feature*, contains)`

| Tool | Reads | Facts |
|---|---|---|
| `health` | `/api/health/report`, `/api/health/history` | `health_check` for every check that is not ok, and always for `Disk space` and `Memory`; `all_ok` when none failed and the report was read; `disk_over_time` and `memory_over_time` (first, last, highest, since) |
| `search_log` | `/api/system-log?limit=100&from=…`; `level` is `warn` (default), `error` or `all`; `days` 1-30, default 7 | `log_line` (at, source, message cut at 200), newest first; `no_log_lines`. With `feature`, also `source=platform&search=<Name>` lines that start `<Name>:`, merged by time |
| `module_log` | `/api/modules/{id}/logs?lines=200`; `feature` may be `platform` | last 30 lines, or those containing `contains` (any case), as `module_line`; `no_log_lines` |

- [ ] **Step 1: Write the failing tests:**

```go
func TestHealth(t *testing.T)            // disk 61 -> 94 over the samples appears in disk_over_time
func TestHealthWithoutHistory(t *testing.T) // history 404 -> checks stay, one unknown "unreadable"
func TestSearchLog(t *testing.T)         // feature "Wiki" includes the platform's "Wiki: exited" line; sends from= for days
func TestSearchLogBadDays(t *testing.T)  // "0", "31", "x" -> ErrBadArgs
func TestModuleLog(t *testing.T)         // 500 lines -> only the newest, within the limit; token=abc and x@y.com hidden
func TestModuleLogUnknownFeature(t *testing.T) // "../etc" -> no_feature, no logs request in state.Seen
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, unknown tool.
- [ ] **Step 3: Implement.** When the newest log lines are kept, the cut happens in the tool, so the runner's limit does not drop the newest.
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Add the health and log tools"

### Task 6: Changes, backups, updates, servers, VPN

**Files:**
- Create: `internal/tools/who_changed.go`, `backups.go`, `updates.go`, `servers.go`, `vpn.go`, and a `_test.go` beside each

**Interfaces:**
- Produces: tools `who_changed(about, person, days)`, `backups()`, `updates()`, `servers()`, `vpn(person)`

| Tool | Reads | Facts |
|---|---|---|
| `who_changed` | `/api/audit?limit=200&from=…`; `days` 1-30, default 7 | `change` (at, actor, action, target), `change_refused` when status is 400 or more; `person` filters actor, `about` filters action and target, both by substring, any case; an `admin` actor is "the administrator"; `no_changes` |
| `backups` | `/api/backup/config` (only `schedule`, `destination`), `/api/backup/history` | `schedule`, `destination`, last 5 runs as `backup_ok` / `backup_failed` / `backup_running`; `never_ran` |
| `updates` | `/api/platform/update`, `/api/modules` | `platform_update` / `platform_current` / `platform_unreadable`, `module_update`, `modules_current` as `unknown` |
| `servers` | `/api/servers` | `server` (name, status, free disk, modules); `no_servers`. Never the address |
| `vpn` | `/api/vpn/users` | `vpn_access` (name, key expiry) or `vpn_no_access`; `device_waiting` for devices not in group `vpn-approved`; `vpn_unavailable` when `available` is false; `person` matched as in Task 4 |

- [ ] **Step 1: Write the failing tests:**

```go
func TestWhoChanged(t *testing.T)   // "ben" finds disable-user on ben; admin email never appears; 403 entry is change_refused
func TestBackups(t *testing.T)      // fakeplatform.StorageKey absent; failed run keeps its cleaned error
func TestUpdates(t *testing.T)      // no Latest -> platform_unreadable, not "current"
func TestServers(t *testing.T)      // offline server is a problem; address absent
func TestVPN(t *testing.T)          // unapproved device waits; approved does not; available=false -> only vpn_unavailable
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, unknown tool.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Add the change, backup, update, server and VPN tools"

### Task 7: Product notes and the `guide` tool

**Files:**
- Create: `internal/tools/guide.go`, `internal/tools/guide_test.go`, `internal/tools/notes/<module id>.md` (one per directory in `modules/`), plus `notes/users-and-access.md`, `notes/backup.md`, `notes/servers.md`, `notes/updates.md`

**Interfaces:**
- Produces: tool `guide(topic*)`, notes embedded with `//go:embed notes/*.md`

A note is a title line and three short sections, `What it does`, `Needs`, `When it fails`, at most 1,200 characters in all. Every claim comes from `README.md`, the module's `manifest.yaml` or the code; where the fix is not known, the note says so.

`guide` scores notes by how many words of `topic` are in the file name or title (3 points each) or the body (1 point), returns the best one as `note` facts (one per non-empty line), names up to two others in `see_also`, and gives `no_note` when nothing scores.

- [ ] **Step 1: Write the failing tests:**

```go
func TestEveryModuleHasANote(t *testing.T) // each ../../../../*/manifest.yaml id has notes/<id>.md
func TestNotesShape(t *testing.T)          // three headings, <= 1200 characters
func TestGuide(t *testing.T)               // "wiki will not start" -> wiki note; "zzz" -> no_note; staff -> ErrNotAllowed
```

- [ ] **Step 2: Run `GOTEST`.** Expected: FAIL, no notes.
- [ ] **Step 3: Write the notes and implement `guide`.**
- [ ] **Step 4: Run `GOTEST`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Teach the assistant how ITBox works"

### Task 8: The rights matrix, and the tools against a real ITBox

**Files:**
- Create: `internal/tools/rights_test.go`, `cmd/tool/main.go`
- Modify: `docs/superpowers/specs/2026-12-30-ai-think-design.md` (only if the real run shows the design wrong)

**Interfaces:**
- Produces: `go run ./cmd/tool -platform URL -session VALUE <tool> [name=value ...]`, printing one English fact per line

- [ ] **Step 1: Write `TestRights`:** for every tool in `For(platform.Admin)`, with valid arguments: admin gets facts with no `not_allowed`; staff and nobody get `ErrNotAllowed` and `state.Seen` stays empty; an admin cookie the platform rejects gives only `not_allowed`; no request in `state.Seen` is other than GET. Also `For(platform.Staff)` and `For(platform.Nobody)` are empty, and `len(For(platform.Admin)) == 12`.
- [ ] **Step 2: Run `GOTEST`.** Expected: all `ok` (the behaviour exists; if it fails, fix the tool).
- [ ] **Step 3: Write `cmd/tool`.**
- [ ] **Step 4: Run it against the Docker-in-Docker test install `ai-e2e`.** Start the container, sign in as its administrator, run all twelve tools. Expected: no `unreadable` or `not_allowed` where the module is installed, facts match what the panel shows, no secrets in any output. A mismatch with the fake is a bug: fix the fake and the tool, test first. Stop the container afterwards.
- [ ] **Step 5: Run `GOTEST`, then commit** "Check every tool's rights, and try them on a running ITBox"
