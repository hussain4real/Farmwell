---
title: Backing up a non-laravel application
weight: 2
---

This package is tailor-made for use inside Laravel Go applications. But with a little bit of good will you can use it to back up non-Laravel applications as well.

To do so install Laravel Go on the same server where your non-Laravel application runs. In the Laravel app install this package using the [installation instructions](../installation-and-setup). Set `Config.Files.Include` to the paths of the non-Laravel application you wish to back up.

Do not forget to configure the database as well. Put its credentials in Laravel's `config.Config.Database.Connections` and select the connection name through `Config.Databases`.

When running `laravel backup:run` on the command line, the application will be backed up.
