# Wiki
Keywords: page pages

## What it does
Company wiki with history, search and permissions per page. Employees sign in with the company account.

## Needs
The platform's database; company accounts.

## When it fails
A person who cannot see a page may lack permission for that page, or the group has Wiki off under Users, Access. A full disk stops the database and with it the wiki. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
