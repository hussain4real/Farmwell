---
title: Requirements
weight: 3
---

This backup package requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.4.0` or newer. Unlike the PHP package, it supports Windows as well as Linux and macOS. ZIP creation does not require an external executable.

The package needs free disk space where it can create backups. Ensure that you have at least as much free space as the total size of the files you want to back up.

Make sure `mysqldump` is installed on your system if you want to back up MySQL databases.

Make sure `mariadb-dump` is installed on your system if you want to back up MariaDB databases.

Make sure `pg_dump` is installed on your system if you want to back up PostgreSQL databases.

Make sure `sqlite3` is installed on your system if you want to back up SQLite databases. SQLite must be file-backed, as an external process cannot read the application's in-memory database.

Make sure `mongodump` is installed on your system if you want to back up MongoDB databases.

Laravel Go includes its Slack notification channel, so no extra module is needed to send Slack notifications.
