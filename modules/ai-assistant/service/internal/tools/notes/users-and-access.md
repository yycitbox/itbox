# Users and access
Keywords: sign login log password locked forgot account user disabled cannot

## What it does
Accounts and groups are on the Users page. Under Access, features are ticked on or off per group; a person is refused only when all their groups have it off. People in no group are allowed.

## Needs
The Identity (OpenLDAP) feature.

## When it fails
Cannot sign in: check disabled, or locked after wrong passwords (wait five minutes or reset). An administrator's password reset signs the person out everywhere.
