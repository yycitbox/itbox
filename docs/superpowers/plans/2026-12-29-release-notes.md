# Release Notes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Settings → Updates shows what a release changes, grouped by Core and module, before the admin presses Update.

**Architecture:** A hand-written `CHANGELOG.md` in the repository root. The backend reads the copy at the release's tag from GitHub, parses it, and returns the relevant versions with the existing `GET /api/platform/update`. `SettingsUpdate.vue` renders them.

**Tech Stack:** Go (huma), Vue 3 + vue-i18n, vitest, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-29-release-notes-design.md`

## Global Constraints

- Notes are short plain English for the admin, not commit messages. Not translated.
- Missing notes or no GitHub never block or change the Update button.
- No notes for releases before 1.6.1. No notes on the Module Store page.
- Work on branch `release-notes`. Commits carry only Majid's name, no Claude trailers. No tag, no release.

## Review Focus

- GitHub unreachable or `CHANGELOG.md` missing at the tag (404): Updates card works as before, and the 5-second progress polling doesn't refetch each time (Task 2).
- Admin several releases behind: every missed version listed, newest first, none newer than the offered release (Task 2).
- Messy file (Windows line endings, text before the first version, wrapped bullet lines): no lost or broken entries (Task 2).

---

### Task 1: A release reports its real version

`backend/internal/version/version.go` says `1.4.0` in the tags v1.5.0 to v1.6.1, and nothing overrides it at build time. So an updated panel keeps offering the same release, and "which notes are new" would be wrong.

**Files:**
- Create: `CHANGELOG.md`, `backend/internal/version/version_test.go`
- Modify: `backend/internal/version/version.go`, `.github/workflows/publish-images.yml`

**Interfaces:**
- Produces: `CHANGELOG.md` format: `## X.Y.Z` per release (newest first), `### <Core or a module's manifest name>`, `- ` bullets. `version.Version = "1.6.1"`.

- [ ] **Step 1: Write the failing test** `TestChangelogMatchesVersion` in `version_test.go`. It reads `../../../CHANGELOG.md` and `../../../modules/*/manifest.yaml`:
  - the first `## ` heading equals `Version`
  - every `### ` title is `Core` or a manifest's `name:` value
- [ ] **Step 2:** `cd backend && go test ./internal/version/` — FAIL, no CHANGELOG.md.
- [ ] **Step 3:** Set `Version = "1.6.1"`. Create `CHANGELOG.md` with a `## 1.6.1` section written from `git log v1.6.0..v1.6.1`. Above it, a short comment on the format and the release steps: bump `version.go`, add the section, bump changed modules' manifest versions, tag.
- [ ] **Step 4:** In `publish-images.yml`, after "Read version from the tag", add a step that fails unless `version.go` contains `Version = "<tag version>"`. With the test, this stops a tag without notes.
- [ ] **Step 5:** Run the test — PASS. Commit (including the spec and this plan).

### Task 2: The API returns the notes

**Files:**
- Create: `backend/internal/api/releasenotes.go`, `backend/internal/api/releasenotes_test.go`
- Modify: `backend/internal/api/platformupdate.go`, `backend/internal/api/api.go` (cache fields)

**Interfaces:**
- Consumes: the file format from Task 1; `s.UpdateRepo`, `newerVersion`.
- Produces:
  - `type ReleaseSection struct { Title string "title"; Items []string "items" }`
  - `type ReleaseNotes struct { Version string "version"; Sections []ReleaseSection "sections" }` (JSON tags as quoted)
  - `parseChangelog(text string) []ReleaseNotes`
  - `(s *Server) releaseNotes(ctx context.Context, current, latest string) []ReleaseNotes`
  - `PlatformUpdate.Notes []ReleaseNotes` (`json:"notes"`, never null)

- [ ] **Step 1: Write the failing tests**
  - `TestParseChangelog`: input with a preamble, `\r\n` endings, two versions, and a bullet continued on an indented line. Assert versions in file order, section titles, and the continued bullet joined with one space.
  - `TestReleaseNotesRange`: `httptest` server serving versions 1.9.0, 1.8.0, 1.7.0, 1.6.1. `releaseNotes(ctx, "1.6.1", "1.8.0")` returns 1.8.0, 1.7.0. `releaseNotes(ctx, "1.8.0", "1.8.0")` returns only 1.8.0.
  - `TestReleaseNotesMissing`: server answers 404. Result is empty and non-nil; two calls make one request.
- [ ] **Step 2:** `cd backend && go test ./internal/api/ -run 'Changelog|ReleaseNotes'` — FAIL, undefined.
- [ ] **Step 3: Implement.**
  - URL: env `UPDATE_CHANGELOG_URL`, else `https://raw.githubusercontent.com/<UpdateRepo>/v<tag>/CHANGELOG.md`; empty repo and no env means no notes. `<tag>` is `latest` if newer than `current`, else `current`.
  - 5-second timeout, 1 MiB limit. Cache per tag for `latestKeptFor`, failures included, with its own mutex.
  - Range: newer than `current` and not newer than `latest`; when there is no newer release, `current` only.
  - Set `Notes` in `platformUpdate`. Failures are silent apart from one `syslog.Warn`.
- [ ] **Step 4:** `cd backend && go test ./internal/api/ ./internal/version/` — PASS.
- [ ] **Step 5:** Commit.

### Task 3: Settings shows the notes

**Files:**
- Modify: `frontend/src/components/SettingsUpdate.vue`, `frontend/src/locales/{en,fr,es,fa}.json`, `frontend/tests/unit/platformUpdate.test.ts`, `README.md` ("Updating the platform")

**Interfaces:**
- Consumes: `notes: { version: string; sections: { title: string; items: string[] }[] }[]` from Task 2.
- Produces: i18n key `update.whatsNew` = "What's new in {version}", translated in each locale.

- [ ] **Step 1: Write the failing tests**
  - update available: before clicking anything, text contains "What's new in 1.4.0", "Phone System" and the bullet; `update-start` exists.
  - up to date with notes: they sit inside a `<details>` (closed by default) whose `<summary>` is "What's new in 1.3.1".
  - `notes: []` or absent: no "What's new" text, button unchanged.
- [ ] **Step 2:** `cd frontend && npx vitest run tests/unit/platformUpdate.test.ts` — FAIL.
- [ ] **Step 3: Implement.** Newer release: one heading per version, section title and list, above the buttons (stays visible while confirming). Up to date: the `<details>`. Plain text interpolation only, `dir="ltr"` on the notes (English inside the Persian panel). Add a paragraph to the README.
- [ ] **Step 4:** `cd frontend && npm test && npm run build` — PASS.
- [ ] **Step 5:** Check the real screen on the dev stack with `UPDATE_TAGS_URL` and `UPDATE_CHANGELOG_URL` pointed at a local stand-in offering 1.7.0.
- [ ] **Step 6:** Commit.
