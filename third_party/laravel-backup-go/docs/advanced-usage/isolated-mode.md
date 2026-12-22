---
title: Isolated mode
weight: 5
---

If your application's scheduler is running on multiple servers, you may limit the backup job to only execute on a single server.

To indicate that the task should run on only one server, use the `--isolated` option when running the task:

```sh
laravel backup:run --isolated
```

The first server to obtain the task secures an atomic lock to prevent other servers from running backup commands at the same time. In the Go package this lock is shared across commands and configuration profiles, and expires after 24 hours.

Your application must use a shared cache store such as Redis or a database. All servers must communicate with the same central cache server. The in-memory store cannot coordinate different servers.

The following commands support the `--isolated` option:

- `backup:run`
- `backup:clean`
- `backup:monitor`
- `backup:list`

## Isolating a backup started from code

A backup or cleanup that your own code starts, such as a queued job, can take the same lock. Set `Isolated` in its options. While a backup command or another isolated operation holds the lock, the call returns `backup.ErrBusy` without running:

```go
func (job BackupJob) Handle(ctx context.Context) error {
    _, err := backup.From(ctx).Run(ctx, backup.RunOptions{Isolated: true})
    if errors.Is(err, backup.ErrBusy) {
        return nil
    }
    return err
}
```

`backup.CleanOptions` has the same `Isolated` field. Isolation is opt-in, so calls without it do not take the lock.

The lock stays held across retries and is released when the operation finishes, including on errors or cancellation. A busy call does not dispatch `BackupHasFailed`. Commands that cannot acquire the lock still print "Another backup command is already running" and exit successfully.
