# Antivirus stage 1: proof on a real install

2027-01-01, on a throwaway install (Docker inside Docker) with LDAP, File Share
1.0.6 and Antivirus. ClamAV 1.5.5.

## Worked

- Install, including the memory check.
- The EICAR test virus was refused (403) when uploaded: plain, inside a zip, with
  a Persian or percent-encoded name, over an existing file (the original stayed
  intact), as a ranged write, and through the web file browser (which shows a
  message).
- Refused files are listed in quarantine, and the webhook receives an alert.
- Restore works, and the same content is accepted afterwards. If the name has
  been taken since, the file comes back as "name (2).ext".
- File Share cannot be uninstalled while Antivirus is installed.
- A file saved while the engine was stopped was quarantined by the next sweep.
- A killed engine restarts: noticed in about 6 seconds, working about 20
  seconds later. A normal stop is immediate.

## Numbers

- Engine memory peak: 1685 MiB after loading and a 200 MB upload, 1799 MiB
  during a full definition download, test and reload. Limit 3 GB, no kill.
- App memory peak: 212 MiB of 256.
- Upload time, with / without scanning: 1 MB 0.04-0.2 s / 0.13 s;
  200 MB about 14 s / 3.2 s.

## Found here and fixed

- Office retried a refused save forever.
- A killed engine was never restarted: it stays listed as a zombie, which the
  first version of the check counted as running.
- The first start raised "virus definitions are old", because the ClamAV image's
  definitions are used until the first update is loaded. The alert now waits
  until they have stayed old for an hour. Covered by unit tests, not re-run on
  an install.

## Seen, not changed

- When the engine is stopped, the platform's own recovery starts it again within
  about 4 minutes and reports that. The "not working for 15 minutes" alert
  therefore did not fire here; it is covered by unit tests only.

## Not tested

- A Windows mapped drive.
- A phone.
- A real davfs mount.
- A save from the real Office editor.
