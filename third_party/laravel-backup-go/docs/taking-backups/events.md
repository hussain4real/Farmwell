---
title: Events
weight: 2
---

These events are fired during the backup process.

## BackupWasSuccessful

`backup.BackupWasSuccessful`

This event is fired when the zip file containing all files that should be backed up has successfully been copied to a destination filesystem.

It has two exported fields:

- `DiskName`: a string containing the name of the destination disk.
- `BackupName`: a string containing the name of the backup.

## BackupHasFailed

`backup.BackupHasFailed`

This event is fired when something goes wrong while backing up.

It has three exported fields:

- `Err`: an error containing more information on what went wrong.
- `DiskName`: a string containing the name of the destination disk. An empty string means the failure was not tied to one destination.
- `BackupName`: a string containing the name of the backup.

## BackupManifestWasCreated

`backup.BackupManifestWasCreated`

Internally the package builds up a manifest of files. This manifest contains the dumps of the databases and any files that are selected for backup. All the files in the manifest will be zipped.

It has one exported field `Manifest`, a pointer to `backup.Manifest`.

## BackupZipWasCreated

`backup.BackupZipWasCreated`

This event is fired right after the zip file containing the database dumps and selected files is created, and before that zip is copied to the backup destinations. You can use this event to do last minute manipulations on the created zip file.

It has one exported field `Path` which contains a path to the created zip file.

## DumpingDatabase

`backup.DumpingDatabase`

This event is fired before dumping a database. You can use it to do last minute manipulations on the dump.

It has one exported field `Database`, a pointer to `backup.Database` containing the connection name, filename and dump function. To customize the underlying DB Dumper settings, use `Config.Dump.Configure`.

Use `laravel.ListenAtDispatch` for listeners that change the manifest, zip file or database dump so they run before the backup proceeds.
