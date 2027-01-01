# Updates

## What it does
Settings, Updates shows a newer OfficeMarmot release and what changes; the Module Store updates features. A database snapshot is taken first.

## Needs
The internet, to fetch the release.

## When it fails
It stops without changing anything if images cannot be downloaded or setup files were edited on the server. A failed feature update goes back to the old version. To undo a platform update run sudo ./scripts/undo-update.sh on the server.
