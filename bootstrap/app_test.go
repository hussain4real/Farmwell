package bootstrap

import (
	"strings"
	"testing"

	backup "github.com/spatie/laravel-backup-go"
	pdf "github.com/spatie/laravel-pdf-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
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

func TestDBConnectionNormalization(t *testing.T) {
	setBaseEnv := func(t *testing.T, dbConnection string) {
		t.Helper()
		t.Setenv("APP_KEY", "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
		t.Setenv("APP_ENV", "testing")
		t.Setenv("APP_DEBUG", "false")
		t.Setenv("DB_CONNECTION", dbConnection)
		t.Setenv("DATABASE_URL", "sqlite::memory:")
		t.Setenv("SESSION_DRIVER", "memory")
		t.Setenv("CACHE_STORE", "memory")
		t.Setenv("MAIL_MAILER", "log")
		t.Setenv("QUEUE_CONNECTION", "sync")
		t.Setenv("BROADCAST_CONNECTION", "discard")
	}

	t.Run("accepts legacy single-connection DB_CONNECTION when DATABASE_URL is set", func(t *testing.T) {
		setBaseEnv(t, "pgsql")
		app, err := laravel.New(Options())
		if err != nil {
			t.Fatalf("expected laravel.New to succeed with legacy DB_CONNECTION=pgsql, got: %v", err)
		}
		if err := app.Close(); err != nil {
			t.Fatalf("app.Close failed: %v", err)
		}
	})

	t.Run("rejects unknown custom DB_CONNECTION", func(t *testing.T) {
		setBaseEnv(t, "unknown_conn")
		app, err := laravel.New(Options())
		if app != nil {
			_ = app.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "unknown_conn") {
			t.Fatalf("expected error naming unknown_conn, got: %v", err)
		}
	})
}

func TestApplyPostgresSSLConfig(t *testing.T) {
	t.Run("appends DB_SSLMODE without overwriting existing params", func(t *testing.T) {
		env := config.NewEnv(map[string]string{"DB_SSLMODE": "require"})
		got := applyPostgresSSLConfig("postgres://user:pass@db.example.com:5432/farmwell?application_name=farmwell", env)
		if !strings.Contains(got, "sslmode=require") || !strings.Contains(got, "application_name=farmwell") {
			t.Fatalf("unexpected DSN: %s", got)
		}
	})

	t.Run("preserves explicit sslmode in URL", func(t *testing.T) {
		env := config.NewEnv(map[string]string{"DB_SSLMODE": "disable"})
		const raw = "postgresql://user:pass@db.example.com:5432/farmwell?sslmode=verify-full&sslrootcert=/custom.crt"
		got := applyPostgresSSLConfig(raw, env)
		if got != raw {
			t.Fatalf("expected existing sslmode and sslrootcert to be preserved verbatim, got: %s", got)
		}
	})

	t.Run("applies DB_SSLROOTCERT and PGSSLROOTCERT when sslrootcert is absent", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"DB_SSLMODE":     "verify-full",
			"DB_SSLROOTCERT": "/etc/ssl/custom-db.crt",
		})
		got := applyPostgresSSLConfig("postgres://user:pass@db.example.com:5432/farmwell", env)
		if !strings.Contains(got, "sslmode=verify-full") || !strings.Contains(got, "sslrootcert=%2Fetc%2Fssl%2Fcustom-db.crt") {
			t.Fatalf("unexpected DSN with DB_SSLROOTCERT: %s", got)
		}

		pgEnv := config.NewEnv(map[string]string{
			"DB_SSLMODE":    "verify-ca",
			"PGSSLROOTCERT": "/etc/ssl/pg-root.crt",
		})
		gotPG := applyPostgresSSLConfig("postgres://user:pass@db.example.com:5432/farmwell", pgEnv)
		if !strings.Contains(gotPG, "sslmode=verify-ca") || !strings.Contains(gotPG, "sslrootcert=%2Fetc%2Fssl%2Fpg-root.crt") {
			t.Fatalf("unexpected DSN with PGSSLROOTCERT: %s", gotPG)
		}
	})

	t.Run("leaves sqlite URLs unchanged", func(t *testing.T) {
		env := config.NewEnv(map[string]string{"DB_SSLMODE": "require"})
		const raw = "sqlite:storage/database.sqlite"
		if got := applyPostgresSSLConfig(raw, env); got != raw {
			t.Fatalf("got %q, want %q", got, raw)
		}
	})
}
