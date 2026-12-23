package tests

import (
	"testing"

	pdf "github.com/spatie/laravel-pdf-go"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	opts := bootstrap.Options()
	for i, pkg := range opts.Packages {
		if _, ok := pkg.(*pdf.Package); ok {
			opts.Packages[i] = pdf.New(func(cfg *pdf.Config) {
				fake := &pdf.FakeDriver{}
				cfg.Drivers = map[string]pdf.Driver{"fake": fake}
				cfg.Driver = "fake"
			})
		}
	}

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"DATABASE_URL":         "sqlite::memory:",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, opts, with...)
}
