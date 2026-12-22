---
title: Events
weight: 2
---

These events are fired during the cleanup process.

## CleanupWasSuccessful

`backup.CleanupWasSuccessful`

This event is fired when old backups are successfully removed from a destination filesystem.

It has two exported fields:

- `DiskName`: a string containing the name of the destination disk.
- `BackupName`: a string containing the name of the backup.

## CleanupHasFailed

`backup.CleanupHasFailed`

This event is fired when something goes wrong while cleaning up.

It has three exported fields:

- `Err`: an error containing more information on what went wrong.
- `DiskName`: a string containing the name of the destination disk. An empty string means the failure was not tied to one destination.
- `BackupName`: a string containing the name of the backup.
