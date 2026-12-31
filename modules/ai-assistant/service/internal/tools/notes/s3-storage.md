# Backup Storage (Garage)

## What it does
Storage on this server used as a backup destination. It has no screen of its own; it is managed from the Backup page.

## Needs
Disk space. Backups kept on the same server are lost with it: add an SFTP or AWS destination.

## When it fails
A full disk makes backups fail. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
