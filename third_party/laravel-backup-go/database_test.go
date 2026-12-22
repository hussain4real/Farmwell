package backup_test

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dbdumper "github.com/spatie/db-dumper-go"
	backup "github.com/spatie/laravel-backup-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestSQLiteBackupCanBeRestoredWithFilteringAndCompression(t *testing.T) {
	binary, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 is required for the native restore test")
	}
	root := t.TempDir()
	source := filepath.Join(root, "source.sqlite")
	sql := "CREATE TABLE entries (label TEXT, payload BLOB, amount INTEGER);" +
		"INSERT INTO entries VALUES ('O''Reilly', X'0001FF', 7), ('日本語', X'102030', 19);" +
		"CREATE TABLE logs (message TEXT); INSERT INTO logs VALUES ('do not back up');"
	if output, err := exec.CommandContext(t.Context(), binary, source, sql).CombinedOutput(); err != nil {
		t.Fatalf("create source database: %s %v", output, err)
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{backup.New(func(cfg *backup.Config) {
			cfg.Files.Include = []string{}
			cfg.VerifyBackup = true
			cfg.Dump.Configure = func(_ string, dumper *dbdumper.Dumper) error {
				dumper.ExcludeTables = []string{"logs"}
				return nil
			}
			cfg.Profiles = map[string]func(*backup.Config){"compressed": func(cfg *backup.Config) {
				cfg.Dump.FilenameBase = backup.ConnectionFilename
				cfg.Dump.TimestampLayout = "2006-01-02"
				cfg.Dump.Extension = "dump"
				cfg.Dump.Compressor = dbdumper.GzipCompressor{}
			}}
		})},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.App.Name = "database-backup"
			cfg.App.BasePath = root
			cfg.Database.URL = "sqlite:source.sqlite"
			cfg.Database.Default = ""
			cfg.Filesystems.Disks = map[string]config.Disk{"local": config.LocalDisk{Root: filepath.Join(root, "backups")}}
		},
	}, laraveltest.Env(map[string]string{"BACKUP_NAME": "", "BACKUP_ARCHIVE_PASSWORD": "", "BACKUP_MAIL_TO": ""}))
	client.TravelTo(time.Date(2026, 12, 2, 12, 30, 40, 0, time.UTC))
	for _, profile := range []string{"", "compressed", ""} {
		if profile != "" {
			if _, err := exec.LookPath("gzip"); err != nil {
				t.Log("gzip is unavailable, skipping the compressed restore")
				continue
			}
		}
		ctx := client.Context()
		report, err := backup.From(ctx).Run(ctx, backup.RunOptions{OnlyDB: true, Profile: profile})
		if err != nil {
			t.Fatal(err)
		}
		entry := "db-dumps/sqlite-default-database.sql"
		if profile != "" {
			entry = "db-dumps/sqlite-default-2026-12-02.dump.gz"
		}
		files := contents(t, filepath.Join(root, "backups", filepath.FromSlash(report.Filename)))
		dump, ok := files[entry]
		if !ok || len(files) != 1 {
			t.Fatalf("archive entries = %v, wanted %s", files, entry)
		}
		if profile != "" {
			reader, err := gzip.NewReader(strings.NewReader(dump))
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(reader)
			reader.Close()
			if err != nil {
				t.Fatal(err)
			}
			dump = string(data)
		}
		restored := filepath.Join(t.TempDir(), "restored.sqlite")
		restore := exec.CommandContext(t.Context(), binary, restored)
		restore.Stdin = strings.NewReader(dump)
		if output, err := restore.CombinedOutput(); err != nil {
			t.Fatalf("restore: %s %v", output, err)
		}
		query := "SELECT label || '|' || hex(payload) || '|' || amount FROM entries ORDER BY amount; SELECT count(*) FROM sqlite_master WHERE name='logs';"
		output, err := exec.CommandContext(t.Context(), binary, restored, query).CombinedOutput()
		if err != nil || strings.ReplaceAll(string(output), "\r\n", "\n") != "O'Reilly|0001FF|7\n日本語|102030|19\n0\n" {
			t.Fatalf("restored data = %q, %v", output, err)
		}
	}
}

func TestDatabaseAdapterResolvesFinalConnectionsAndReadReplicas(t *testing.T) {
	for _, test := range []struct {
		name       string
		connection config.Connection
		driver     dbdumper.Database
		host       string
		port       int
		user       string
		database   string
		filename   string
	}{
		{"mysql", config.Connection{URL: "mysql://reader:private@primary:3308/app?charset=utf8mb4", ReadHosts: []string{"replica"}}, dbdumper.MySQL, "replica", 3308, "reader", "app", "mysql-app.sql"},
		{"mariadb", config.Connection{URL: "mariadb://base:private@base/app", WriteURL: "mariadb://writer:private@writer:3309/live"}, dbdumper.MariaDB, "writer", 3309, "writer", "live", "mariadb-live.sql"},
		{"postgres", config.Connection{URL: "postgres://base:private@primary/app", ReadHosts: []string{"postgres://reader:private@replica:5439/reporting"}}, dbdumper.PostgreSQL, "replica", 5439, "reader", "reporting", "postgresql-reporting.sql"},
		{"mongo", config.Connection{URL: "mongodb://reader:private@mongo:27019/audit"}, dbdumper.MongoDB, "mongo", 27019, "reader", "audit", "mongodb-audit.archive"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stop := errors.New("captured dump source")
			client, _ := newApp(t, func(cfg *backup.Config) {
				cfg.Databases = []string{"reporting"}
				cfg.Dump.Configure = func(name string, d *dbdumper.Dumper) error {
					if name != "reporting" || d.Database != test.driver || d.Host != test.host || d.Port != test.port || d.UserName != test.user || d.Password != "private" || d.DBName != test.database {
						return errors.New("wrong connection settings")
					}
					if test.name == "mysql" && d.DefaultCharacterSet != "utf8mb4" {
						return errors.New("missing character set")
					}
					return nil
				}
			}, laravel.ListenAtDispatch(func(_ context.Context, e backup.DumpingDatabase) error {
				if e.Database.Filename != test.filename {
					return fmt.Errorf("filename = %q", e.Database.Filename)
				}
				return stop
			}))
			ctx := client.Context()
			config.From(ctx).Database.Connections = map[string]config.Connection{"reporting": test.connection}
			if _, err := backup.From(ctx).Run(ctx, backup.RunOptions{OnlyDB: true}); !errors.Is(err, stop) {
				t.Fatal(err)
			}
		})
	}
}

func TestDatabaseAdapterRejectsUnsupportedSourcesWithoutLeakingCredentials(t *testing.T) {
	for _, raw := range []string{"sqlite::memory:", "sqlite:file::memory:?cache=shared", "sqlite:temporary?mode=memory", "mysql://user:private%zz@host/db", "oracle://user:private@host/db"} {
		t.Run(strings.Split(raw, ":")[0], func(t *testing.T) {
			client, _ := newApp(t, func(cfg *backup.Config) { cfg.Databases = []string{"default"} })
			ctx := client.Context()
			config.From(ctx).Database.URL = raw
			_, err := backup.From(ctx).Run(ctx, backup.RunOptions{OnlyDB: true})
			if !errors.Is(err, backup.ErrInvalidConfig) || strings.Contains(err.Error(), "private") {
				t.Fatalf("rejected URL error = %v", err)
			}
		})
	}
}
