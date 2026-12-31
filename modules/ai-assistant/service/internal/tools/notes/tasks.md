# Tasks

## What it does
Task boards with columns and cards, assignees and due dates. A board is visible to its members only; its admin adds members.

## Needs
The Identity (OpenLDAP) feature.

## When it fails
Someone who cannot see a board is probably not a member of it. The administrator can give a board a new admin but cannot read the cards. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
