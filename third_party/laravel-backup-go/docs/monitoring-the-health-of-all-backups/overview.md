---
title: Monitoring the health of all backups
weight: 1
---

The package can check the health of backups for every application where it is installed. A backup is considered unhealthy if the date of the latest backup is too far in the past to be useful or if the backups use too much storage space.

## Installation

We recommend setting up a separate Laravel Go installation to do the monitoring, preferably on a separate server. This ensures you will be notified of unhealthy backups even if one of the applications you are monitoring is broken.

We also recommend using a central storage disk, like S3, for your backups when using monitoring. You can still use monitoring for local disks but you'll have to add the monitoring to the app which runs the backups.

To install the monitor follow the regular [installation instructions](../installation-and-setup).
Instead of scheduling the `backup:run` and `backup:clean` commands, schedule the monitor command:

```go
package commands

import (
    "context"

    "go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
    s.Command("backup:monitor").DailyAt("03:00")
}
```

If you want, you can still schedule `backup:run` and `backup:clean` to back up the monitoring application itself.

## Specifying which backups should be monitored

This is the part of the configuration where you specify which applications should be monitored and when the monitor should consider the backups of a particular application unhealthy:

```go
cfg.Monitors = []backup.Monitor{
    {
        Name: "my-application",
        Disks: []string{"s3"},
        Checks: []backup.HealthCheck{
            backup.MaximumAge(24 * time.Hour),
            backup.MaximumStorage(5000 * 1024 * 1024),
        },
    },
}
```

The `MaximumAge` check fails when there are no backups or the latest backup is at least the specified age. If you don't need this check, just remove it.

The `MaximumStorage` check fails if the total size of your backups is greater than the specified number of bytes. If you don't need this check, just remove it.

The `Name` of a monitor should match the `Config.Name` of the application that is being backed up.

## Get notifications of (un)healthy backups

You can receive notifications when the monitor finds an unhealthy or healthy backup.
Read the section on [notifications](../sending-notifications/overview) to learn more.

## Checking all backups

To see the status of all monitored destination filesystems, use this command:

```sh
laravel backup:list
```

The Go command prints JSON with names, disks, reachability, backup dates, sizes and failed checks rather than a table.

In code, `Service.Statuses` returns the same listing. To read or delete a listed archive, resolve its disk with `Service.Disk`, which applies `Config.ResolveDisk` and the configuration profile as the commands do:

```go
disk, err := backup.From(ctx).Disk(ctx, "", status.Disk)
if err != nil {
    return err
}
return disk.Delete(ctx, status.Backups[0].Path)
```

The default `ResolveDisk` returns Laravel's `*storage.Disk`, so you can also stream an archive with its `ReadStream` method or send it from a handler with `web.DiskDownload(disk.(*storage.Disk), path, "")`.
