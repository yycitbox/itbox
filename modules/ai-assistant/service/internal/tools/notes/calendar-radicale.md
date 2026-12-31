# Calendar

## What it does
A company calendar and a personal one per employee in the portal. Phone and desktop calendar apps can subscribe with the company login (CalDAV).

## Needs
Works with the Identity (OpenLDAP) feature for company logins.

## When it fails
An account made before this feature was installed has no app login until the person signs in to the portal once, or the password is reset. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
