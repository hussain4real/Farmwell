---
title: Encrypt backup archives
weight: 4
---

It's common to encrypt backups before storing them somewhere to prevent unauthorized access.
To do so you can configure this package to use client-side symmetric zip file password encryption before storing the archive somewhere.

By default you only have to define the `BACKUP_ARCHIVE_PASSWORD` environment variable in your `.env` file.

If you want to customize this, set `Archive.Password` and `Archive.Encryption` in the package's configuration callback:

```go
cfg.Archive.Password = "your-archive-password"
cfg.Archive.Encryption = backup.AES256
```

The supported encryption values are `backup.NoEncryption`, `backup.AES128`, `backup.AES192` and `backup.AES256`. An empty value or `"default"` selects AES-256.

Encryption is applied while the archive is being built. Encryption only runs when a password is set and the encryption algorithm is not `backup.NoEncryption`.

It's important to try this workflow and also to decrypt a backup archive.
So you know that it works and you have a working backup restore solution.

**Warning:** the default macOS app to unarchive ZIPs may not open encrypted ZIP files.
You should use an app like [The Unarchiver](https://theunarchiver.com/) or [BetterZip](https://macitbetter.com/).
