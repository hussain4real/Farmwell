package bootstrap

import (
	"testing"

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
