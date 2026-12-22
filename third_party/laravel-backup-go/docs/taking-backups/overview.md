---
title: Taking backups
weight: 1
---

You can back up your app by running:

```sh
laravel backup:run
```

If you want to back up to a specific disk instead of all disks, run:

```sh
laravel backup:run --only-to-disk=name-of-your-disk
```

If you only need to back up the db, run:

```sh
laravel backup:run --only-db
```

If you only need to back up the files, and want to skip dumping the databases, run:

```sh
laravel backup:run --only-files
```

You can set a custom filename for the backup zip:

```sh
laravel backup:run --filename=my-backup.zip
```

Or append a suffix to the default filename:

```sh
laravel backup:run --filename-suffix=extra
```

The Go package inserts a hyphen before the suffix, so this produces a filename ending in `-extra.zip`.

You can exclude additional directories or files at runtime:

```sh
laravel backup:run --exclude=storage/logs --exclude=storage/debugbar
```

You can override the backup destination path:

```sh
laravel backup:run --destination-path=custom/path
```

To disable notifications for a specific run:

```sh
laravel backup:run --disable-notifications
```

You can set a timeout in seconds for the backup process. In Go, this cancels the operation through its context:

```sh
laravel backup:run --timeout=600
```

You can configure the number of retry attempts:

```sh
laravel backup:run --tries=3
```

To run a backup with a specific configuration profile:

```sh
laravel backup:run --config=backup_database
```

<div class="alert -warning">
Be very careful with `--only-db` and `--only-files`. When monitoring backups, the package **does not** make
a distinction between full backups and a backup which only contains files or databases. It may be the case that you will not be able to recover from a partial backup.
</div>

## Configuration

### Determining the content of the backup

This section of the configuration determines which files and databases will be backed up. Most options should be self explanatory.

```go
backup.New(func(cfg *backup.Config) {
    cfg.Name = "my-application"
    cfg.Files.Include = []string{"public", "storage/app"}
    cfg.Files.Exclude = []string{"storage/app/cache", "storage/app/*.tmp"}
    cfg.Files.RelativePath = "."
    cfg.Files.FollowLinks = false
    cfg.Files.IgnoreUnreadableDirectories = false
    cfg.Databases = []string{"default", "reporting"}
    cfg.Disks = []string{"local", "s3"}
})
```

The specified databases will be dumped and, together with the selected files, zipped. The zip file will be named `<Name>/<2006-01-02-15-04-05>.zip`, using Go's timestamp layout.

The more files you need to back up, the bigger the zip will become. Make sure there's enough free space on your disk to create the zip file. After the source zip file has been copied to all destinations, it will be deleted.

### Running backups with a specific configuration

If you want to back up different areas of your Laravel application separately, for example with different schedules, database connections, filesystem disks, or cleanup settings, you can create custom backup configuration profiles.

#### Example

Register additional profiles in the package's configuration callback:

```go
cfg.Profiles = map[string]func(*backup.Config){
    "backup_database": func(cfg *backup.Config) {
        cfg.Files.Include = []string{}
        cfg.Databases = []string{"default"}
        cfg.Name = "database"
    },
}
```

```sh
laravel backup:run --config=backup_database
laravel backup:clean --config=backup_database
```

This allows different schedules, retention settings, and target destinations for each backup scope.

### Determining the destination of the backup

The zipped backup can be copied to one or more filesystems. This section of the configuration is where you specify those destination filesystems.

```go
cfg.Disks = []string{"local", "s3"}
```

The default value of `Config.Disks` is a slice containing only `local`. Beware! If you only use the local disk to take backups and that disk crashes you will have nothing left but tears. Having a backup is not the same as having a backup strategy!

We highly recommend that you configure some extra disks in Laravel's filesystem configuration and add them as destination filesystems for the backup. Those disks should use external servers or services such as S3.

If you need custom storage behavior, set `Config.ResolveDisk` to return an implementation of `backup.Disk`.

By default, a failure copying the zip file to one filesystem stops the backup. Set `Config.ContinueOnFailure` to `true` to try the other configured filesystems. At least one destination must accept the archive for the operation to succeed.

## Get notifications when a backup goes wrong

You can receive a notification when a backup goes wrong. Read the section on [notifications](../sending-notifications/overview) to find out more.
