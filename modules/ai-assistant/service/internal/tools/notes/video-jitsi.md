# Video Calls
Keywords: camera microphone meeting room

## What it does
Video calls on this server. A room is a link, and anyone with the link can join.

## Needs
Browsers allow camera and microphone only over HTTPS (Video Calls has its own HTTPS address). Remote users need UDP 10000 open.

## When it fails
No camera or microphone: check the address is HTTPS and the browser was allowed. No sound or picture from outside: check UDP 10000 in the firewall. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
