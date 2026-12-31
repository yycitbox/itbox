# Health and alerts
Keywords: alert alerts disk full memory health warning dashboard slow

## What it does
The Dashboard shows health checks of running features, disk space and backups. With an alert address (a Slack, Teams, Mattermost or Discord webhook) in Settings, a message is posted when a check turns bad, warns or recovers. A missing or stopped service is started again within minutes.

## Needs
The alert address is optional; without it problems show only on the Dashboard and in the system log.

## When it fails
No alerts: check the alert address in Settings. A nearly full disk stops uploads, backups and the database: free space or add disk. Use Disable to keep a feature stopped.
