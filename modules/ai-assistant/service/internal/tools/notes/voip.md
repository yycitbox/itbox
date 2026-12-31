# Phone System
Keywords: audio call calls extension voicemail ring desk softphone

## What it does
Office phones: extensions, a main number that rings a group, voicemail, a phone menu and one outside SIP line. 0 is the main number, *97 voicemail, *43 an echo test.

## Needs
UDP ports 5060 and 20000-20999 free on the server, and a fixed network address for the server. Away from the office it works over the VPN with office-network access on.

## When it fails
If the server's address changed, restart the feature. No audio or no registration: check those ports, and that the phone is on the office network or VPN.
