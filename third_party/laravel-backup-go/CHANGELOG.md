# Changelog

All notable changes will be documented here.

## v0.1.2

- Require Laravel Go v0.2.0 and use its lazy cache locks.
- Rename `Disk.Metadata` to `Disk.Stat` to retain native storage compatibility. Custom disks must rename that method too.

## v0.1.1

- Skip broken symlinks when following links is disabled, instead of failing the backup during path resolution.
- Use DB Dumper Go v0.1.1 to preserve SQLite user tables with names resembling the reserved prefix.

## v0.1.0

- Create file and database backups with Laravel Go, stream archives to multiple disks and verify them before upload.
- Support AES ZIP encryption, configurable dumpers, lifecycle events, notifications, retention and health checks.
- Register backup:run, backup:clean, backup:monitor and backup:list with typed profiles, retries and isolated execution.
- Preserve the PHP documentation hierarchy and customization boundaries through Go contracts.
