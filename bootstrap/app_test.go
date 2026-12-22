package bootstrap

import (
	"testing"

	backup "github.com/spatie/laravel-backup-go"
	pdf "github.com/spatie/laravel-pdf-go"
)

func TestConfigurePDF(t *testing.T) {
	t.Run("falls back to CLOUDFLARE_KEY and defaults driver to cloudflare", func(t *testing.T) {
		cfg := pdf.Config{Driver: "browsershot"}
		configurePDF(&cfg, "cf-legacy-key", "")

		if cfg.Cloudflare.Token != "cf-legacy-key" {
			t.Fatalf("got token %q, want %q", cfg.Cloudflare.Token, "cf-legacy-key")
		}
		if cfg.Driver != "cloudflare" {
			t.Fatalf("got driver %q, want %q", cfg.Driver, "cloudflare")
		}
	})

	t.Run("preserves explicit CLOUDFLARE_API_TOKEN and LARAVEL_PDF_DRIVER", func(t *testing.T) {
		cfg := pdf.Config{
			Driver:     "chrome",
			Cloudflare: pdf.CloudflareDriver{Token: "cf-api-token"},
		}
		configurePDF(&cfg, "cf-legacy-key", "chrome")

		if cfg.Cloudflare.Token != "cf-api-token" {
			t.Fatalf("got token %q, want %q", cfg.Cloudflare.Token, "cf-api-token")
		}
		if cfg.Driver != "chrome" {
			t.Fatalf("got driver %q, want %q", cfg.Driver, "chrome")
		}
	})
}

func TestConfigureBackup(t *testing.T) {
	t.Run("wires explicit source directory and disables built-in database dump when password is set", func(t *testing.T) {
		cfg := backup.Config{}
		configureBackup(&cfg, "/tmp/backup-source", "/tmp/backup-temp", "secret-pw")

		if len(cfg.Files.Include) != 1 || cfg.Files.Include[0] != "/tmp/backup-source" {
			t.Fatalf("got Files.Include %v, want [/tmp/backup-source]", cfg.Files.Include)
		}
		if cfg.Files.Exclude == nil || len(cfg.Files.Exclude) != 0 {
			t.Fatalf("got Files.Exclude %#v, want empty non-nil slice", cfg.Files.Exclude)
		}
		if cfg.Files.RelativePath != "/tmp/backup-source" {
			t.Fatalf("got Files.RelativePath %q, want %q", cfg.Files.RelativePath, "/tmp/backup-source")
		}
		if cfg.Databases == nil || len(cfg.Databases) != 0 {
			t.Fatalf("got Databases %#v, want empty non-nil slice", cfg.Databases)
		}
		if cfg.Archive.Password != "secret-pw" {
			t.Fatalf("got Archive.Password %q, want %q", cfg.Archive.Password, "secret-pw")
		}
		if cfg.TemporaryDirectory != "/tmp/backup-temp" {
			t.Fatalf("got TemporaryDirectory %q, want %q", cfg.TemporaryDirectory, "/tmp/backup-temp")
		}
	})

	t.Run("keeps defaults when source or password is empty", func(t *testing.T) {
		cfg := backup.Config{}
		configureBackup(&cfg, "/tmp/backup-source", "", "")

		if cfg.Files.Include != nil || cfg.Databases != nil || cfg.Files.RelativePath != "" {
			t.Fatalf("expected defaults to stay untouched, got %+v", cfg)
		}
		if cfg.TemporaryDirectory != "" {
			t.Fatalf("got TemporaryDirectory %q, want empty", cfg.TemporaryDirectory)
		}
	})
}
