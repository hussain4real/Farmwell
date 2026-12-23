package bootstrap

import (
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	backup "github.com/spatie/laravel-backup-go"
	medialibrary "github.com/spatie/laravel-medialibrary-go"
	pdf "github.com/spatie/laravel-pdf-go"
	permission "github.com/spatie/laravel-permission-go"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	laravelmw "go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	appmw "app/middleware"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	var (
		cloudflareKey                string
		pdfDriver                    string
		backupSource                 string
		backupTemp                   string
		backupPassword               string
		queueTable                   = "jobs"
		authenticatedSessionLifetime = appmw.DefaultAuthenticatedSessionLifetime
	)

	return laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			cloudflareKey = env.String("CLOUDFLARE_KEY")
			pdfDriver = env.String("LARAVEL_PDF_DRIVER")
			backupSource = env.String("FARMWELL_BACKUP_SOURCE")
			backupTemp = env.String("FARMWELL_BACKUP_TEMP")
			backupPassword = env.String("BACKUP_ARCHIVE_PASSWORD")
			if mins := env.Int("SESSION_AUTHENTICATED_LIFETIME", 0); mins > 0 {
				authenticatedSessionLifetime = time.Duration(mins) * time.Minute
			}
			configure(cfg, env)
			if conn, ok := cfg.Queue.Connections["database"]; ok && strings.TrimSpace(conn.Table) != "" {
				queueTable = strings.TrimSpace(conn.Table)
			}
			if cfg.Queue.Default != "" {
				if conn, ok := cfg.Queue.Connections[cfg.Queue.Default]; ok && conn.Driver == "database" && strings.TrimSpace(conn.Table) != "" {
					queueTable = strings.TrimSpace(conn.Table)
				}
			}
		},
		Packages: []laravel.Package{
			permission.New(func(cfg *permission.Config) {
				cfg.Teams = true
			}),
			medialibrary.New(func(cfg *medialibrary.Config) {
				cfg.Disk = "farmwell_private"
			}),
			pdf.New(func(cfg *pdf.Config) {
				configurePDF(cfg, cloudflareKey, pdfDriver)
			}),
			backup.New(func(cfg *backup.Config) {
				cfg.Name = "Farmwell"
				cfg.Disks = []string{"farmwell_backups"}
				cfg.Archive.Encryption = backup.AES256
				cfg.VerifyBackup = true
				cfg.Retention = backup.Retention{
					AllDays:     7,
					WeeklyWeeks: 4,
				}
				cfg.Monitors = []backup.Monitor{
					{
						Name:   "Farmwell",
						Disks:  []string{"farmwell_backups"},
						Checks: []backup.HealthCheck{backup.MaximumAge(48 * time.Hour)},
					},
				}
				// Operations workflows report backup failures through job status.
				cfg.Notifications.Channels = map[string][]string{}
				configureBackup(cfg, backupSource, backupTemp, backupPassword)
			}),
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Webhooks,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Global.Prepend(appmw.RewriteTeamPath{})
			m.Web.Prepend(appmw.RestoreTeamPath{})

			sessionMW := appmw.StartFarmwellSession{
				AuthenticatedLifetime: authenticatedSessionLifetime,
			}
			inserted := false
			for i, mw := range m.Web {
				switch mw.(type) {
				case laravelmw.StartSession, *laravelmw.StartSession:
					m.Web = slices.Insert(m.Web, i, web.Middleware(sessionMW))
					inserted = true
				}
				if inserted {
					break
				}
			}
			if !inserted {
				m.Web.Prepend(sessionMW)
			}

			m.Web.Append(
				auth.Session[models.User]{},
				appmw.HandleAppearance{},
				appmw.EnsurePlatformImpersonationValid{},
				appmw.EnsurePilotPhoneAccess{},
				appmw.SetTeamUrlDefaults{},
				appmw.SignalQueuedWork{},
			)

			m.Web.Append(inertia.Middleware{
				Share:     appmw.ShareInertia,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:       []db.Driver{postgres.Driver, sqlite.Driver},
		QueryListener: appmw.NewQueueInsertListener(func() string { return queueTable }),
		Migrations:    migrations.All,
		Schema:        schema.Dumps,
		Seeders:       seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Register: func(app *laravel.Registrar) error {
			sessionCfg := app.Config().Session
			app.SessionStore("database", appmw.NewAuthenticatedDatabaseSessionStore(
				sessionCfg.Table,
				sessionCfg.Connection,
				sessionCfg.Lifetime,
				authenticatedSessionLifetime,
			))
			app.Mailer("cloudflare", services.NewCloudflareMailer(
				app.Env().String("CLOUDFLARE_ACCOUNT_ID"),
				app.Env().String("CLOUDFLARE_KEY"),
			))
			app.AIProvider("gemini", services.NewGeminiProvider(app.Config().AI, app.Config().App.BasePath))
			app.AIProvider("openai", services.NewOpenAIProvider(app.Config().AI, app.Config().App.BasePath))
			listeners.WireHooks()

			return nil
		},
		Services: laravel.BuildServices(services.New),
	}
}

func configurePDF(cfg *pdf.Config, cloudflareKey, pdfDriver string) {
	if cfg.Cloudflare.Token == "" {
		cfg.Cloudflare.Token = cloudflareKey
	}

	if pdfDriver == "" {
		cfg.Driver = "cloudflare"
	}
}

func configureBackup(cfg *backup.Config, source, temp, password string) {
	if source != "" && password != "" {
		cfg.Files.Include = []string{source}
		cfg.Files.Exclude = []string{}
		cfg.Files.RelativePath = source
		cfg.Databases = []string{}
		cfg.Archive.Password = password
	}

	if temp != "" {
		cfg.TemporaryDirectory = temp
	}
}

func configure(cfg *config.Config, env *config.Env) {
	if cfg.Database.URL == "" {
		cfg.Database.URL = env.String("DB_URL")
	}
	cfg.Database.URL = applyPostgresSSLConfig(cfg.Database.URL, env)
	if cfg.Database.Default != "" {
		if _, exists := cfg.Database.Connections[cfg.Database.Default]; !exists && cfg.Database.URL != "" {
			switch strings.ToLower(cfg.Database.Default) {
			case "pgsql", "postgres", "postgresql", "sqlite":
				cfg.Database.Default = ""
			}
		}
	}

	if cfg.Filesystems.Disks == nil {
		cfg.Filesystems.Disks = make(map[string]config.Disk)
	}

	if strings.EqualFold(env.String("FARMWELL_PRIVATE_DISK", "local"), "r2") || strings.EqualFold(env.String("FARMWELL_PRIVATE_DISK", "local"), "s3") {
		cfg.Filesystems.Disks["farmwell_private"] = config.S3Disk{
			Bucket:    env.String("AWS_BUCKET"),
			Region:    env.String("AWS_DEFAULT_REGION", "auto"),
			Endpoint:  env.String("AWS_ENDPOINT"),
			PathStyle: true,
			Credentials: config.AWSCredentials{
				AccessKeyID:     env.String("AWS_ACCESS_KEY_ID"),
				SecretAccessKey: env.String("AWS_SECRET_ACCESS_KEY"),
			},
		}
	} else {
		cfg.Filesystems.Disks["farmwell_private"] = config.LocalDisk{
			Root: "storage/app/private/farmwell",
		}
	}

	if strings.EqualFold(env.String("FARMWELL_BACKUP_DISK", "local"), "r2") || strings.EqualFold(env.String("FARMWELL_BACKUP_DISK", "local"), "s3") {
		cfg.Filesystems.Disks["farmwell_backups"] = config.S3Disk{
			Bucket:    env.String("BACKUP_R2_BUCKET"),
			Region:    env.String("BACKUP_R2_REGION", "auto"),
			Endpoint:  env.String("BACKUP_R2_ENDPOINT"),
			PathStyle: true,
			Credentials: config.AWSCredentials{
				AccessKeyID:     env.String("BACKUP_R2_ACCESS_KEY_ID"),
				SecretAccessKey: env.String("BACKUP_R2_SECRET_ACCESS_KEY"),
			},
		}
	} else {
		cfg.Filesystems.Disks["farmwell_backups"] = config.LocalDisk{
			Root: env.String("FARMWELL_BACKUP_ROOT", "storage/app/backups"),
		}
	}
}

func applyPostgresSSLConfig(rawURL string, env *config.Env) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || env == nil {
		return rawURL
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "postgres://") && !strings.HasPrefix(lower, "postgresql://") {
		return rawURL
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return rawURL
	}

	q := parsed.Query()
	changed := false

	if q.Get("sslmode") == "" {
		if sslMode := strings.TrimSpace(env.String("DB_SSLMODE")); sslMode != "" {
			q.Set("sslmode", sslMode)
			changed = true
		}
	}

	if q.Get("sslrootcert") == "" {
		rootCert := strings.TrimSpace(env.String("PGSSLROOTCERT"))
		if rootCert == "" {
			rootCert = strings.TrimSpace(env.String("DB_SSLROOTCERT"))
		}
		if rootCert == "" {
			mode := strings.ToLower(q.Get("sslmode"))
			if mode == "verify-ca" || mode == "verify-full" {
				for _, candidate := range []string{"/etc/ssl/certs/farmwell-supabase.crt", "certs/supabase-ca.crt"} {
					if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
						rootCert = candidate
						break
					}
				}
			}
		}
		if rootCert != "" {
			q.Set("sslrootcert", rootCert)
			changed = true
		}
	}

	if !changed {
		return rawURL
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}
