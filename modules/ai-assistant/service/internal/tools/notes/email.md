# Email

## What it does
Read, send and search company email bought from an outside provider (IMAP and SMTP). This server keeps a copy. Mail and passwords of mailboxes are not in backups: after a restore people enter the password again.

## Needs
The Identity (OpenLDAP) feature and a mailbox at a provider. Gmail needs an app password. Zoho needs IMAP switched on and a paid plan. Microsoft 365 mailboxes are not supported.

## When it fails
Check the mailbox address and password, and that the server can reach the provider. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
