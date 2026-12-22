---
title: Introduction
weight: 1
---

This Laravel Go package creates a backup of your application. The backup is a zipfile that contains all files in the directories you specify along with a dump of your database. The backup can be stored on any of the filesystems you have configured. The package can also notify you via mail, Slack or a custom notification provider when something goes wrong with your backups.

Feeling paranoid about backups? Don't be! You can back up your application to multiple filesystems at once.

Once installed, making a backup of your files and databases is very easy. Just run this command:

```sh
laravel backup:run
```

In addition to making the backup, the package can also clean up old backups, monitor the health of the backups, and show an overview of all backups.

## We have badges!

[![Latest version](https://img.shields.io/github/v/release/spatie/laravel-backup-go?style=flat-square)](https://github.com/spatie/laravel-backup-go/releases)
[![MIT licensed](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat-square)](https://github.com/spatie/laravel-backup-go/blob/main/LICENSE.md)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/laravel-backup-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/laravel-backup-go/actions/workflows/ci.yml)
