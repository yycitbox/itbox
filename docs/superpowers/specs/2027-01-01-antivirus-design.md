# Antivirus module: design

Status: design asked for 2027-01-01; waiting for review.

## Intent
Stop known malware from spreading through OfficeMarmot: files saved to the file
server, and attachments opened in Email, Chat and Wiki. Everything is scanned on
the customer's server. No file or file name leaves it.

## Goals
- Scan every file saved to the file share, by any route.
- Scan email, chat and wiki attachments.
- Scan existing files weekly and on demand.
- Quarantine what is found, alert the admin, keep a report and a log.
- Update definitions automatically.
- Optional. Off means no cost at all; on, it must not starve other modules.

## Non-goals
- Protecting staff computers.
- Mail read on phones or Outlook: it goes straight from the mail provider.
- Files sent straight to S3 Storage.
- Detecting ransomware behaviour. File versions and backups cover that.
- Third-party signature packs; sending samples or hashes anywhere.

## Anti-goals
- Never call it "ransomware protection" or promise that a clean file is safe.
- A broken scanner must not stop the office from saving files.

## Approaches
1. **One optional module that the others call (chosen).** One engine in memory,
   one place for quarantine and reports.
2. A scanner inside each module: less wiring, several copies in memory.
3. A host-level scanner watching disks: high privileges, and it sees files only
   after they are saved.

Engine: ClamAV, the only full open-source local engine we know of. Commercial
engines need per-customer licences. Our service talks to the engine through one
small interface (scan a stream, report version), so another can be added later.

## The module
`modules/antivirus`, category security, requires `fileshare-webdav`.

| Container | What | Network | Memory limit |
|---|---|---|---|
| `engine` | official `clamav/clamav` image, pinned by digest: clamd and freshclam | module's own only (it has a route out for updates) | 3 GB |
| `app` | our Go service: scan API, sweeps, quarantine, admin API | module's own, and `edge` as `itbox-antivirus` | 256 MB |

clamd's port has no password, so it is never on `edge`.

Volumes: `definitions` and `quarantine` (neither backed up), and the file
share's `webdav_data`, mounted as an external volume.

### Memory
- `needs_memory_mb: 3072`.
- The install check today blocks only under half the need. Add a manifest flag,
  `strict_memory: true`, that blocks below the full figure, with the existing
  message.
- `ConcurrentDatabaseReload no`, so a definition reload does not hold two copies.
  Scans pause during a reload.
- The figure is an estimate. Measure it, including a definition update, before
  release. freshclam's test load of new definitions may also double memory; turn
  that test off only if the measurement shows it is needed.

## Scan API
`POST /scan` on `itbox-antivirus:8080`, body = the file, headers = where it came
from, path and user. Answers `clean`, `infected` (with the threat name) or
`unscanned` (with the reason). For `infected`, the service has already kept a
copy in quarantine, recorded the event and alerted.

It is not published through nginx. Any module container on `edge` could call it;
the worst a rogue one can do is add false events, so quarantine has a total size
limit (2 GB, oldest removed first).

## Uploads to the file share
In `publishUpload` (`fileshare-webdav/service/atomic.go`), after the bytes are
written and synced and before the file gets a name:

1. Send the unnamed file to `/scan`.
2. `infected`: answer 403 and drop it. It never appears in any folder, and a file
   it would have replaced stays as it was.
3. Anything else, including no answer within 60 seconds or no module installed:
   publish as today.

The user is the WebDAV login. The web file browser writes with the admin login,
so for those the path, not the user, says whose folder it was.

This covers mapped drives, phones, the web file browser and Office saves. A
ranged write is scanned as the whole resulting file. Copy and move add no new
bytes. The file share needs a new version.

## Existing files
The service walks `webdav_data`, including `.trash`, one file at a time.

- **Catch-up sweep, every 10 minutes:** files changed since the last completed
  catch-up sweep. This is how anything missed at upload (scanner down, starting,
  reloading, timed out) still gets scanned, so the file share keeps no
  "unscanned" list.
- **Full scan:** weekly, Sunday 02:00 by default, and a "Scan now" button. Newer
  definitions catch files that were clean before.

One sweep at a time. An infected file is moved to quarantine. The mark only
advances when a sweep finishes with the engine available.

## Limits
Files over 200 MB are not scanned; each scan report counts and lists them.
Password-protected archives and Office macros are not flagged: both are common
and legitimate. ClamAV's default archive depth and file count limits stay.

## Quarantine
Files are stored under an ID, mode 0600, with original path, user, threat name,
SHA-256 and time. The admin can:
- **Delete** it.
- **Restore** it, which also allows that SHA-256 from then on. The restore asks
  for confirmation and is logged. For an upload that was rejected, it writes the
  file to the path it was meant for, and does not overwrite a newer file.

Items are deleted after 30 days. There is no download button.

## Alerts and logs
- Each detection: an event, a system log line, and the alert webhook
  (`alert_webhook: true` in the manifest's database access).
- Also alerted: engine unavailable for 15 minutes, definitions older than 3 days.
- Events and scan reports are kept one year.

## What people see
- **Admin, Antivirus page:** status (working, starting, down), definition date,
  "Scan now", full-scan day and time, then Quarantine, Scans and Events.
- **Staff:** a rejected upload fails with the computer's own "not permitted"
  message; in the web file browser and attachments, "Blocked: this file contains
  a virus (name)."

## Definitions
freshclam in the official image downloads them and asks nothing about customer
files. First start downloads a few hundred MB; until then the status is
"starting". Sites without internet can enter a mirror address; we do not ship or
host definitions.

## Data
Tables `av_events`, `av_quarantine`, `av_scans`, `av_allowed`, `av_settings`.

## Licensing
ClamAV is GPLv2. It runs unmodified, in its own container, reached over the
network, so it stays separate from our AGPL code. We point customers at the
official image and do not publish our own. Name it as "ClamAV" in the module
description and licence notices.

## Stages
Each stage is usable and released on its own.

1. Module, memory check, upload scanning, catch-up sweep, quarantine, alerts,
   definitions, admin page with status, quarantine and events.
2. Full scan, "Scan now", schedule, scan reports.
3. Email: scan each message as it syncs, and on open if not yet scanned. An
   infected message shows a warning and its attachments cannot be opened, saved,
   forwarded or read by the AI. The provider's copy is not touched.
4. Chat and Wiki: reject an infected attachment at upload.

## Proof before release
On a real install, with the EICAR test file:
- rejected from a Windows and a Linux mapped drive, a phone and the web browser;
- found by a sweep after being added while the engine was stopped;
- uploads still work with the engine stopped;
- an Office save that is rejected does not lose the person's edits;
- quarantine restore;
- memory measured through a definition update, and upload time for 1 MB and
  200 MB files.

## To check during planning
- ClamAV's terms for mirroring definitions (offline sites).
- How the external `webdav_data` volume name is resolved for the compose file.

## Left to the builder
Page layout, table columns, retry intervals and message wording.

## Decided while building stage 1
- Restoring never overwrites a file, newer or not.
- The catch-up sweep starts from the time of installation. Files that were
  already there wait for the full scan of stage 2.
- The definition mirror is an install setting, not a field on the admin page.
- When no copy can be kept (a full disk), an infected upload is still refused,
  and an infected file found by a sweep is left where it is.
- (After review) A restore onto a taken name adds a number, as elsewhere in the
  product, so a refused replacement can be recovered.
- (After review) File Share sends uploads only to an address on its own
  container networks, so a name answered by the office's DNS gets nothing.
- (After review) The same content at the same path is quarantined once, and a
  path raises at most one alert an hour.
