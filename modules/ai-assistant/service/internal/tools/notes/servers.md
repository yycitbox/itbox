# Second servers

## What it does
A feature (today the Phone System) can run on a second machine, managed from the one panel. Add it under Servers and run the command shown there.

## Needs
Fixed addresses for both machines on the office network, and UDP 51871 between them.

## When it fails
Offline: check the machine is on and connected. Calls keep working while the main server is off. After restoring onto new hardware, run a new join command on each second server.
