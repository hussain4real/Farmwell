---
title: Events
weight: 3
---

These events are fired by the monitor.

## HealthyBackupWasFound

`backup.HealthyBackupWasFound`

This event is fired when the monitor deems the backups on a destination filesystem to be healthy.

It has two exported fields:

- `DiskName`: a string containing the name of the destination disk.
- `BackupName`: a string containing the name of the backup.

## UnhealthyBackupWasFound

`backup.UnhealthyBackupWasFound`

This event is fired when the monitor deems the backups on a destination filesystem to be unhealthy. It will also be fired if the monitor cannot read from a destination filesystem.

It has three exported fields:

- `DiskName`: a string containing the name of the destination disk.
- `BackupName`: a string containing the name of the backup.
- `Failures`: a slice of `backup.Failure` values, each containing a `Check` and `Message` describing what health check failed and why.
