---
title: Creating your custom health check
weight: 2
---

You can create your own custom health check by implementing `backup.HealthCheck`. That interface contains one method you should implement:

```go
type HealthCheck interface {
    Check(context.Context, backup.Destination, []backup.Backup) error
}
```

If your check determines that the backup is not healthy, it should return an error describing what went wrong.

Register your custom health check in `Config.Monitors`. You can also use `backup.HealthCheckFunc` for a function-based check:

```go
cfg.Monitors = []backup.Monitor{{
    Name: "my-application",
    Disks: []string{"local"},
    Checks: []backup.HealthCheck{
        backup.HealthCheckFunc(func(ctx context.Context, destination backup.Destination, backups []backup.Backup) error {
            if len(backups) < 2 {
                return errors.New("at least two backups are required")
            }
            return nil
        }),
    },
}}
```

The backups are sorted newest first. To see examples of health checks, read the code of `backup.MaximumAge` and `backup.MaximumStorage` provided by the package.
