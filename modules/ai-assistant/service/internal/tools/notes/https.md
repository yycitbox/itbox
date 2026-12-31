# HTTPS
Keywords: certificate expired warning browser secure ssl camera

## What it does
Optional encrypted access, off by default, switched on in Settings. ITBox can make its own certificate authority and certificates for its address and each feature's address, renewed when ITBox restarts.

## Needs
Each device must trust ITBox's authority once: download /api/ca.crt and install it. Browsers allow camera and microphone only over HTTPS.

## When it fails
A browser warning usually means the device does not trust the authority yet: install /api/ca.crt. For an expired certificate, check which certificate source is chosen under Settings, Connection; ITBox's own are renewed by restarting ITBox.
