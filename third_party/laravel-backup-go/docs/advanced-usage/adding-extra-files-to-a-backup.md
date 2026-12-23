---
title: Adding extra files to a backup
weight: 1
---

The package ships with a `BackupManifestWasCreated` event that enables you to add additional files to the backup zip file.

When the backup process starts, the package creates a manifest of all files selected for backup. Once the manifest has been created, a zip file is made containing all the files in the manifest. The zip file will be copied to the backup destinations you configured.

If you need to add additional files to a particular backup, you can do so between the creation of the manifest and the creation of the zip file.

Right after the manifest is created and before the zip file is created the `backup.BackupManifestWasCreated` event is fired. Its `Manifest` field is a pointer to `backup.Manifest`.

You can use that event to add extra files to the manifest. Register this listener in `laravel.Options.Listeners`. Use `ListenAtDispatch` so the files are added before archive creation, even inside a transaction:

```go
Listeners: []laravel.Listener{
    laravel.ListenAtDispatch(func(ctx context.Context, e backup.BackupManifestWasCreated) error {
        e.Manifest.Add("/path/to/generated-report.csv")
        return nil
    }),
},
```

Import `"context"`, `backup "github.com/spatie/laravel-backup-go"` and `laravel "go.laravel.com"`.
