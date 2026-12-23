# Back up application files and databases, clean old backups and monitor their health

[![Latest version](https://img.shields.io/github/v/release/spatie/laravel-backup-go?style=flat-square)](https://github.com/spatie/laravel-backup-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/laravel-backup-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/laravel-backup-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/laravel-backup-go.svg)](https://pkg.go.dev/github.com/spatie/laravel-backup-go)

This Laravel Go package [creates a backup of your application](https://spatie.be/docs/laravel-backup-go/v1/taking-backups/overview). The backup is a zip file that contains all files in the directories you specify along with a dump of your database. The backup can be stored on any of the filesystems you have configured in Laravel.

Feeling paranoid about backups? No problem! You can back up your application to multiple filesystems at once.

Once installed taking a backup of your files and databases is very easy. Just issue this command:

```sh
laravel backup:run
```

But we didn't stop there. The package also provides [a backup monitor to check the health of your backups](https://spatie.be/docs/laravel-backup-go/v1/monitoring-the-health-of-all-backups/overview). You can be [notified via several channels](https://spatie.be/docs/laravel-backup-go/v1/sending-notifications/overview) when a problem with one of your backups is found.
To avoid using excessive disk space, the package can also [clean up old backups](https://spatie.be/docs/laravel-backup-go/v1/cleaning-up-old-backups/overview).

## Support us

[<img src="https://spatie.be/github-ad-image/laravel-backup-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/laravel-backup-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.4.0` or newer.

```sh
go get github.com/spatie/laravel-backup-go
```

You'll find registration instructions and full documentation on [our documentation site](https://spatie.be/docs/laravel-backup-go/v1/installation-and-setup).

## Usage

```sh
laravel backup:run
laravel backup:clean
laravel backup:monitor
laravel backup:list
```

See the [documentation](https://spatie.be/docs/laravel-backup-go/v1/introduction) for configuration and usage. This is a Go port of [spatie/laravel-backup](https://github.com/spatie/laravel-backup).

## Testing

Run the tests with:

```sh
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/spatie/laravel-backup-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
