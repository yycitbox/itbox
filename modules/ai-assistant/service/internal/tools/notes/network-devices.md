# Network devices

## What it does
Lists every device seen on the office network. A new, unapproved device shows as New and after ten minutes raises an alert to the address in Settings.

## Needs
Must run on a machine plugged into the office network itself. Only the main network is scanned, not a guest network.

## When it fails
A phone with a private Wi-Fi address can look new each time. If nothing is found, check that the server is on the office network. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
