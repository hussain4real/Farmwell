---
title: Installation and setup
weight: 5
---

## Upgrading to v0.1.3

This version requires Laravel Go v0.4.0 or newer. Follow the framework's [upgrade guide](https://github.com/laravel/go-framework/blob/v0.4.0/docs/upgrade.md) when upgrading an application.

## Upgrading to v0.1.2

This version requires Laravel Go v0.2.0 or newer. Custom implementations of `backup.Disk` must rename their `Metadata` method to `Stat`, matching Laravel's `storage.Disk`. The arguments and return values are unchanged.

## Basic installation

You can install this package via Go modules using:

```sh
go get github.com/spatie/laravel-backup-go
```

Register the package in `bootstrap/app.go`. Go packages are registered explicitly rather than through service provider discovery:

```go
package bootstrap

import (
    backup "github.com/spatie/laravel-backup-go"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{
            backup.New(func(cfg *backup.Config) {
                cfg.Name = "my-application"
                cfg.Notifications.MailTo = "your@example.com"
            }),
        },
    }
}
```

Instead of publishing a configuration file, configure the package in the callback passed to `backup.New`.

These are the main defaults you can customize:

```go
backup.New(func(cfg *backup.Config) {
    cfg.Files.Include = []string{"."}
    cfg.Files.Exclude = []string{"vendor", "node_modules", "storage/framework"}
    cfg.Files.FollowLinks = false
    cfg.Files.IgnoreUnreadableDirectories = false
    cfg.Files.RelativePath = ""

    cfg.Disks = []string{"local"}
    cfg.FilenamePrefix = ""
    cfg.ContinueOnFailure = false
    cfg.Archive.Store = false
    cfg.Archive.CompressionLevel = 9
    cfg.Archive.Encryption = backup.AES256
    cfg.VerifyBackup = false
    cfg.Tries = 1
    cfg.RetryDelay = 0

    cfg.Retention = backup.DefaultRetention()
    cfg.CleanupTries = 1
    cfg.CleanupRetryDelay = 0
})
```

By default the package uses the application name, includes the application directory, and dumps the default database if one is configured. Temporary files are stored in `storage/app/backup-temp`. Directories used by the backup process are automatically excluded.

Leave `Files.Include`, `Files.Exclude` and `Databases` nil to use their defaults. Set `Files.Include` or `Databases` to an empty slice to disable that source.

Archive passwords can be set with `BACKUP_ARCHIVE_PASSWORD`. See [encryption](advanced-usage/encrypt-backup-archives), [notifications](sending-notifications/overview), and [monitoring](monitoring-the-health-of-all-backups/overview) for their configuration.

Go archives support Deflate compression, or no compression when `Archive.Store` is true. `Archive.CompressionLevel` applies to unencrypted Deflate archives. Encrypted Deflate archives use the encryption library's default compression level.

## Configuring the backup disk

By default, the backup will be saved on the `local` disk in a directory named after your application.
We recommend that you create a disk named `backups` in Laravel's filesystem configuration and specify that name in `Config.Disks`.

## Scheduling

After you have performed the basic installation you can start using the `backup:run`, `backup:clean`, `backup:list` and `backup:monitor` commands. In most cases you'll want to schedule these commands so you don't have to manually run `backup:run` every time you need a new backup.

The commands can be scheduled in `commands/schedule.go`, just like any other command:

```go
package commands

import (
    "context"

    "go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
    s.Command("backup:clean").DailyAt("01:00")
    s.Command("backup:run").DailyAt("01:30")
}
```

Register this function in `laravel.Options.Schedule` and configure the [Laravel Go scheduler](https://laravel.com/go/docs/scheduling).

Of course, the times used above are just examples. Adjust them to suit your own preferences. It is generally a good idea to avoid the timeslot between 02:00 and 03:00 at night in areas where daylight saving time changes occur, as this sometimes causes a double backup or no backup at all.

If a backup cannot be taken successfully, the `backup:run` command returns a nonzero exit status. You can use the scheduler's `OnFailure` and `OnSuccess` hooks to run code when a scheduled backup fails or succeeds.

## Monitoring

If your application is broken, the scheduled jobs cannot run anymore. You might also simply forget to configure Laravel's scheduler. In either case, you may think backups are being made when in fact nothing is being backed up.

To find out about problems with your backups, the package ships with monitoring functionality. It will inform you when backups become too old or when they take up too much storage.

Learn how to [set up monitoring](monitoring-the-health-of-all-backups/overview).

## Dumping the database

`mysqldump` is used to back up MySQL databases. `pg_dump` is used to dump PostgreSQL databases. If these binaries are not installed in a default location, set `BinaryPath` on the dumper. Only fill in the path to the directory, without the name of the binary itself.

You can also set a timeout for the dump. Unlike the PHP dumper's default of 60 seconds, the Go dumper has no timeout unless you configure one or the calling context has a deadline.

Here's an example for MySQL. Import `dbdumper "github.com/spatie/db-dumper-go"` and `"time"`, then add this to the package configuration callback:

```go
cfg.Dump.Configure = func(name string, dumper *dbdumper.Dumper) error {
    dumper.BinaryPath = "/path/to/the/binary"
    dumper.SingleTransaction = true
    dumper.Timeout = 5 * time.Minute
    dumper.ExcludeTables = []string{"table1", "table2"}
    dumper.ExtraOptions = []string{"--column-statistics=0"}
    return nil
}
```

Use `name` to apply settings only to a particular connection if your application backs up more than one database. For all available options, see [DB Dumper Go](https://github.com/spatie/db-dumper-go).

The database dump can be compressed to decrease disk space usage. To use gzip compression, install `gzip` on your system and set:

```go
cfg.Dump.Compressor = dbdumper.GzipCompressor{}
```

## SkipSsl in MySQL/MariaDB database connection

Set `SkipSSL` to `true` in the dumper configuration to bypass a `TLS/SSL error: self-signed certificate` error while establishing a database connection:

```go
cfg.Dump.Configure = func(name string, dumper *dbdumper.Dumper) error {
    dumper.SkipSSL = true
    return nil
}
```

### Timestamp form of database dumps

By default, database dump filenames do not contain a timestamp. If you would like to add a timestamp, set the Go timestamp layout in the configuration:

```go
cfg.Dump.TimestampLayout = "2006-01-02-15-04-05"
```

This relates to the names of the database dump files within the overall backup zip file that is generated.

### Base name of database dumps

By default, database dump filenames use the database name. For SQLite, the Go package uses the connection name followed by `-database` instead of the database file path.

To use the connection name for dump filenames, set:

```go
cfg.Dump.FilenameBase = backup.ConnectionFilename
```

This relates to the names of the database dump files within the overall backup zip file that is generated.

### File extensions of database dumps

By default, database dump files are named `.sql`, except for the MongoDB driver which uses `.archive`. To override this, set the file extension without a leading dot:

```go
cfg.Dump.Extension = "txt"
```

This relates to the names of the database dump files within the overall backup zip file that is generated.

### Custom database dumpers

If you need a custom database dumper for a driver, set `Config.ResolveDatabase`. This callback receives the context and connection name and returns a `backup.Database`. Its `Filename` field names the dump file, and its `Dump` function writes the dump to the supplied path.
