---
title: Cleaning up old backups
weight: 1
---

Over time the number of backups and the storage required to store them will grow. At some point you will want to clean up old backups.

You can clean up your backups by running:

```sh
laravel backup:clean
```

If you want to clean up backups using a specific configuration profile, run:

```sh
laravel backup:clean --config=backup_database
```

See [running backups with a specific configuration](../taking-backups/overview) for an example profile.

We'll tell you right off the bat that the package by default will never delete the latest backup regardless of its size or age.

## Determining which backups should be deleted

This portion of the configuration determines which backups should be deleted:

```go
cfg.Retention = backup.DefaultRetention()
cfg.Retention.AllDays = 7
cfg.Retention.DailyDays = 16
cfg.Retention.WeeklyWeeks = 8
cfg.Retention.MonthlyMonths = 4
cfg.Retention.YearlyYears = 2
maximum := int64(5000 * 1024 * 1024)
cfg.Retention.MaxBytes = &maximum
```

This package provides an opinionated method to determine which old backups should be deleted. This is how the default retention strategy works:

- It will never delete the latest backup regardless of its size or age.
- It will keep all backups for the number of days specified in `AllDays`.
- For older backups, it will keep the newest backup of each day for `DailyDays` more days.
- After that, it will keep the newest backup of each week for `WeeklyWeeks` more weeks.
- After that, it will keep the newest backup of each month for `MonthlyMonths` more months.
- After that, it will keep the newest backup of each year for `YearlyYears` more years.
- Finally, it will delete the oldest remaining backups until storage use is at or below `MaxBytes`. The latest backup is still protected. Set `MaxBytes` to nil for unlimited storage.

Of course the numbers used in the default configuration can be adjusted to suit your own needs.

## Creating your own strategy

If your requirements are not covered by the default strategy, you can create your own custom strategy.

Implement `backup.CleanupStrategy`, or use `backup.CleanupStrategyFunc` to return the paths of backups that should be deleted:

```go
cfg.Strategy = backup.CleanupStrategyFunc(func(ctx context.Context, backups []backup.Backup) ([]string, error) {
    if len(backups) < 3 {
        return nil, nil
    }
    return []string{backups[len(backups)-1].Path}, nil
})
```

The slice contains `backup.Backup` values sorted by age. The latest backup is the first one in the slice. Don't forget to assign your custom strategy to `Config.Strategy` in the package configuration callback.

## Get notifications when a cleanup goes wrong

You can receive a notification when a cleanup goes wrong. Read the section on [notifications](../sending-notifications/overview) for more info.
