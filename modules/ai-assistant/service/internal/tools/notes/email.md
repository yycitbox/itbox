# Email

## What it does
Read, send and search company email bought from an outside provider (IMAP and SMTP). This server keeps a copy. Mail and passwords of mailboxes are not in backups: after a restore people enter the password again.

## Needs
The Identity (OpenLDAP) feature and a mailbox at a provider. Zoho needs IMAP switched on and a paid plan. Google and Microsoft mailboxes are not supported.

## When it fails
Not yet tried against a real provider account. Check the mailbox address and password, and that the server can reach the provider. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
