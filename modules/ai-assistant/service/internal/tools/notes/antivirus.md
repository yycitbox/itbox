# Antivirus

## What it does
Checks files saved to File Share for known viruses on this server, with ClamAV. A found file is refused or set aside; the administrator can restore or delete it on the Antivirus page. It does not check email attachments or staff computers.

## Needs
File Share and about 3 GB of free memory. The internet or a mirror for definition updates.

## When it fails
Files are still saved, unchecked, and checked once it works again. Loading takes a few minutes. Read the Antivirus page and the log. Old definitions mean no internet.
