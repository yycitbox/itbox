# Backup
Keywords: failed restore key destination schedule overdue

## What it does
Daily by default, encrypted with a backup key shown once on the Backup page. Destinations: this server, SFTP or AWS. Restore everything rebuilds a lost server from SFTP or AWS.

## Needs
No backup runs until the backup key has been saved and confirmed. Keep the key away from the server.

## When it fails
Read the error of the failed run on the Backup page. Check destination details and free disk. Only one backup or restore runs at a time.
