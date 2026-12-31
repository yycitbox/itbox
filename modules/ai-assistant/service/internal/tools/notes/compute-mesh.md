# Compute Mesh (Power Management)

## What it does
Turns company computers on, off or restarts them remotely, even when powered off or hung, using Intel AMT/vPro. Each computer is registered with its AMT address and login.

## Needs
AMT must already be set up in the computer's BIOS (MEBx). This feature does not set it up.

## When it fails
If a button does nothing, check that AMT is provisioned on that computer and that its address and login are right. Check its state in the Module Store (a dead feature shows as stopped, with Enable) and read its log.
