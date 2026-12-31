# Contacts

## What it does
A company address book and a personal one per employee. Phone and desktop apps can add it with the company login (CardDAV).

## Needs
Works with the Identity (OpenLDAP) feature for company logins.

## When it fails
An account made before this feature was installed has no app login until the person signs in to the portal once, or the password is reset. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
