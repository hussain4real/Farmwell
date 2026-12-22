package backup_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	backup "github.com/spatie/laravel-backup-go"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notificationtest"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

func newApp(t testing.TB, change func(*backup.Config), listeners ...laravel.Listener) (*laraveltest.Client, string) {
	t.Helper()
	root := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{backup.New(func(cfg *backup.Config) {
			cfg.Files.Include = []string{filepath.Join(root, "source")}
			cfg.Files.RelativePath = filepath.Join(root, "source")
			cfg.TemporaryDirectory = filepath.Join(root, "temporary")
			cfg.Databases = []string{}
			if change != nil {
				change(cfg)
			}
		})},
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.App.Name = "Final application"
			cfg.App.BasePath = root
			cfg.Filesystems.Disks = map[string]config.Disk{"local": config.LocalDisk{Root: filepath.Join(root, "destination")}}
		},
		Listeners: listeners,
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/backup", func(r *web.Request) *web.Response {
				report, err := backup.From(r).Run(r, backup.RunOptions{OnlyFiles: true})
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(report)
			})
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "", "BACKUP_NAME": "", "BACKUP_ARCHIVE_PASSWORD": "", "BACKUP_MAIL_TO": ""}))
	client.TravelTo(time.Date(2026, 12, 2, 12, 30, 40, 0, time.UTC))
	return client, root
}

func write(t testing.TB, name, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func contents(t testing.TB, filename string) map[string]string {
	t.Helper()
	archive, err := zip.OpenReader(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	result := map[string]string{}
	for _, entry := range archive.File {
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		result[entry.Name] = string(data)
	}
	return result
}

func TestBackupThroughHostRouteUsesFinalDefaultsAndLifecycle(t *testing.T) {
	var extra string
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.VerifyBackup = true
		cfg.Files.Exclude = []string{"source/private"}
	}, laravel.ListenAtDispatch(func(ctx context.Context, e backup.BackupManifestWasCreated) error {
		e.Manifest.Add(extra, extra)
		return nil
	}))
	write(t, filepath.Join(root, "source", ".env"), "APP_NAME=example")
	write(t, filepath.Join(root, "source", "private", "key"), "secret")
	write(t, filepath.Join(root, "source", "private-copy"), "keep")
	extra = filepath.Join(root, "source", "generated.txt")
	write(t, extra, "report")
	if err := os.MkdirAll(filepath.Join(root, "source", "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	sent := notificationtest.New(client)
	client.Get("/backup").AssertOK().AssertSee("Final application/2026-12-02-12-30-40.zip")
	want := map[string]string{".env": "APP_NAME=example", "private-copy": "keep", "generated.txt": "report", "empty/": ""}
	got := contents(t, filepath.Join(root, "destination", "Final application", "2026-12-02-12-30-40.zip"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("archive contents = %#v, want %#v", got, want)
	}
	entries, err := os.ReadDir(filepath.Join(root, "temporary"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary files remain: %v %v", entries, err)
	}
	sent.AssertNothingSent()
}

func TestDatabaseSourcesAreSelectedAndEventsCanReplaceTheDump(t *testing.T) {
	unsafe := false
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Databases = []string{"primary", "reporting"}
		cfg.ResolveDatabase = func(_ context.Context, name string) (backup.Database, error) {
			return backup.Database{Connection: name, Filename: name + ".sql", Dump: func(_ context.Context, file string) error { return os.WriteFile(file, []byte("original"), 0600) }}, nil
		}
	}, laravel.ListenAtDispatch(func(ctx context.Context, e backup.DumpingDatabase) error {
		if unsafe {
			e.Database.Filename = "../outside.sql"
		}
		e.Database.Dump = func(_ context.Context, file string) error {
			return os.WriteFile(file, []byte("custom "+e.Database.Connection), 0600)
		}
		return nil
	}))
	client.Command("backup:run --only-db --db-name=reporting --filename=database.zip").AssertSuccessful()
	got := contents(t, filepath.Join(root, "destination", "Final application", "database.zip"))
	want := map[string]string{"db-dumps/reporting.sql": "custom reporting"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("database archive = %v", got)
	}
	client.Command("backup:run --only-db --only-files").AssertFailed()
	unsafe = true
	ctx := client.Context()
	if _, err := backup.From(ctx).Run(ctx, backup.RunOptions{OnlyDB: true}); !errors.Is(err, backup.ErrInvalidConfig) {
		t.Fatalf("unsafe filename from event = %v", err)
	}
}

func TestFileSelectionSymlinksGlobsAndCancellation(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".hidden", "cache.tmp"), "omit")
	write(t, filepath.Join(root, "data"), "a")
	write(t, filepath.Join(root, "data-copy"), "b")
	selection := backup.FileSelection{Include: []string{root}, Exclude: []string{filepath.Join(root, "data"), filepath.Join(root, "*", "*.tmp")}}
	files, err := selection.Select(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(files, []string{filepath.Join(root, ".hidden"), filepath.Join(root, "data-copy")}) {
		t.Fatalf("selected %v", files)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := selection.Select(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
	if err := os.Symlink(root, filepath.Join(root, "cycle")); err != nil {
		t.Logf("symlink unavailable: %v", err)
		return
	}
	broken := filepath.Join(root, "broken")
	if err := os.Symlink(filepath.Join(root, "missing"), broken); err != nil {
		t.Fatal(err)
	}
	if _, err := selection.Select(t.Context()); err != nil {
		t.Fatalf("unfollowed symlinks must be skipped: %v", err)
	}
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	selection.FollowLinks = true
	if _, err := selection.Select(t.Context()); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle = %v", err)
	}
}

func TestRetentionKeepsEachBandAndProtectsNewestFromQuota(t *testing.T) {
	client, _ := newApp(t, nil)
	client.TravelTo(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	stamp := func(value string) time.Time {
		t.Helper()
		result, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	backups := []backup.Backup{
		{Path: "latest", Date: stamp("2026-12-02T11:00:00Z"), Size: 12},
		{Path: "all", Date: stamp("2026-12-01T11:00:00Z"), Size: 3},
		{Path: "daily", Date: stamp("2026-11-23T14:00:00Z"), Size: 5},
		{Path: "daily-old", Date: stamp("2026-11-23T13:00:00Z"), Size: 7},
		{Path: "weekly", Date: stamp("2026-10-27T14:00:00Z"), Size: 11},
		{Path: "weekly-old", Date: stamp("2026-10-26T14:00:00Z"), Size: 13},
		{Path: "monthly", Date: stamp("2026-08-20T14:00:00Z"), Size: 17},
		{Path: "monthly-old", Date: stamp("2026-08-10T14:00:00Z"), Size: 19},
		{Path: "yearly", Date: stamp("2025-12-20T14:00:00Z"), Size: 23},
		{Path: "yearly-old", Date: stamp("2025-04-10T14:00:00Z"), Size: 29},
		{Path: "expired", Date: stamp("2023-01-01T14:00:00Z"), Size: 31},
	}
	retention := backup.DefaultRetention()
	retention.MaxBytes = nil
	deleted, err := retention.Delete(client.Context(), backups)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"daily-old", "weekly-old", "monthly-old", "yearly-old", "expired"}
	if !reflect.DeepEqual(deleted, want) {
		t.Fatalf("deleted %v, want %v", deleted, want)
	}
	limit := int64(1)
	retention.MaxBytes = &limit
	deleted, err = retention.Delete(client.Context(), backups)
	if err != nil || len(deleted) != len(backups)-1 || slices.Contains(deleted, "latest") {
		t.Fatalf("quota deleted = %v, %v", deleted, err)
	}
}

func TestCleanupAndHealthUseCustomContractsThroughCommands(t *testing.T) {
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Strategy = backup.CleanupStrategyFunc(func(_ context.Context, backups []backup.Backup) ([]string, error) {
			return []string{backups[len(backups)-1].Path}, nil
		})
		cfg.Monitors = []backup.Monitor{{Name: "Final application", Disks: []string{"local"}, Checks: []backup.HealthCheck{
			backup.HealthCheckFunc(func(_ context.Context, _ backup.Destination, backups []backup.Backup) error {
				if len(backups) != 1 {
					return fmt.Errorf("wanted one backup, got %d", len(backups))
				}
				return nil
			}),
		}}}
	})
	write(t, filepath.Join(root, "destination", "Final application", "2026-11-30-12-00-00.zip"), "older")
	write(t, filepath.Join(root, "destination", "Final application", "2026-12-02-12-00-00.zip"), "newer")
	client.Command("backup:monitor").AssertFailed().AssertOutputContains("wanted one backup")
	client.Command("backup:clean").AssertSuccessful()
	client.Command("backup:monitor").AssertSuccessful()
	client.Command("backup:list").AssertSuccessful().AssertOutputContains("2026-12-02T12:00:00Z")
	if _, err := os.Stat(filepath.Join(root, "destination", "Final application", "2026-11-30-12-00-00.zip")); !os.IsNotExist(err) {
		t.Fatalf("old backup still exists: %v", err)
	}
}

func TestProfilesRetriesAndJobReplacementAreOperationScoped(t *testing.T) {
	var names []string
	attempts := 0
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Profiles = map[string]func(*backup.Config){"custom": func(cfg *backup.Config) {
			cfg.Files.Include[0] = "unavailable"
			cfg.Disks[0] = "custom"
			cfg.Tries = 2
			cfg.Run = func(_ context.Context, _ *backup.Service, options backup.RunOptions) (backup.Report, error) {
				attempts++
				if attempts == 1 {
					return backup.Report{}, errors.New("retry me")
				}
				return backup.Report{Filename: "custom-" + options.Filename}, nil
			}
		}}
		cfg.Clean = func(_ context.Context, _ *backup.Service, quiet bool) error {
			names = append(names, fmt.Sprint(quiet))
			return nil
		}
	})
	write(t, filepath.Join(root, "source", "file"), "default profile")
	client.Command("backup:run --config=custom --filename=replacement.zip").AssertSuccessful().AssertOutputContains("custom-replacement.zip")
	client.Command("backup:clean --disable-notifications").AssertSuccessful()
	client.Command("backup:clean").AssertSuccessful()
	client.Command("backup:run --only-files").AssertSuccessful()
	if attempts != 2 || !reflect.DeepEqual(names, []string{"true", "false"}) {
		t.Fatalf("attempts=%d quiet=%v", attempts, names)
	}
}

func TestContinueOnFailureAndCancellationCleanTemporaryFiles(t *testing.T) {
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Disks = []string{"broken", "local"}
		cfg.ContinueOnFailure = true
		cfg.ResolveDisk = func(ctx context.Context, name string) (backup.Disk, error) {
			if name == "broken" {
				return nil, errors.New("unreachable")
			}
			return storage.From(ctx).Disk(name), nil
		}
	})
	write(t, filepath.Join(root, "source", "file"), "value")
	ctx := client.Context()
	report, err := backup.From(ctx).Run(ctx, backup.RunOptions{})
	if err != nil || !reflect.DeepEqual(report.Destinations, []string{"local"}) {
		t.Fatalf("partial backup = %+v, %v", report, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := backup.From(ctx).Run(ctx, backup.RunOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "temporary"))
	if len(entries) != 0 {
		t.Fatalf("temporary files remain: %v", entries)
	}
}

func TestDiskReachesTheArchivesThatStatusesLists(t *testing.T) {
	resolved, other := t.TempDir(), t.TempDir()
	diskAt := func(root string) func(context.Context, string) (backup.Disk, error) {
		return func(ctx context.Context, _ string) (backup.Disk, error) {
			return storage.Build(ctx, config.LocalDisk{Root: root})
		}
	}
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Disks = []string{"backups"}
		cfg.ResolveDisk = diskAt(resolved)
		cfg.Profiles = map[string]func(*backup.Config){"other": func(cfg *backup.Config) { cfg.ResolveDisk = diskAt(other) }}
	})
	write(t, filepath.Join(root, "source", "file"), "value")
	ctx := client.Context()
	service := backup.From(ctx)
	if _, err := service.Run(ctx, backup.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	statuses, err := service.Statuses(ctx, "")
	if err != nil || len(statuses) != 1 || len(statuses[0].Backups) != 1 {
		t.Fatalf("statuses = %+v, %v", statuses, err)
	}
	listed := statuses[0].Backups[0]
	disk, err := service.Disk(ctx, "", statuses[0].Disk)
	if err != nil {
		t.Fatal(err)
	}
	file, err := disk.(*storage.Disk).ReadStream(ctx, listed.Path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	stored, _ := os.ReadFile(filepath.Join(resolved, filepath.FromSlash(listed.Path)))
	if err != nil || len(data) == 0 || !bytes.Equal(data, stored) {
		t.Fatalf("read %d bytes of the %d stored: %v", len(data), len(stored), err)
	}
	elsewhere, err := service.Disk(ctx, "other", statuses[0].Disk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := elsewhere.Stat(ctx, listed.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the other profile's disk holds %s: %v", listed.Path, err)
	}
	if err := disk.Delete(ctx, listed.Path); err != nil {
		t.Fatal(err)
	}
	statuses, err = service.Statuses(ctx, "")
	if err != nil || !statuses[0].Reachable || len(statuses[0].Backups) != 0 {
		t.Fatalf("statuses after delete = %+v, %v", statuses, err)
	}
	if _, err := service.Disk(ctx, "missing", "backups"); !errors.Is(err, backup.ErrInvalidConfig) {
		t.Fatalf("unknown profile = %v", err)
	}
}

func TestIsolatedCommandsRespectAndReleaseTheLock(t *testing.T) {
	client, root := newApp(t, nil)
	write(t, filepath.Join(root, "source", "file"), "value")
	lock := cache.Lock("spatie.backup", time.Hour)
	if ok, err := lock.Acquire(client.Context()); !ok || err != nil {
		t.Fatalf("lock = %v %v", ok, err)
	}
	client.Command("backup:run --isolated").AssertSuccessful().AssertOutputContains("already running")
	if _, err := os.Stat(filepath.Join(root, "destination")); !os.IsNotExist(err) {
		t.Fatalf("isolated command wrote a backup: %v", err)
	}
	if _, err := lock.Release(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("backup:run --isolated").AssertSuccessful()
	if ok, err := lock.Acquire(client.Context()); !ok || err != nil {
		t.Fatalf("command did not release lock: %v %v", ok, err)
	}
	lock.Release(client.Context())
}

func TestIsolatedOperationsFromCodeShareTheCommandsLock(t *testing.T) {
	failures := 0
	client, root := newApp(t, nil, laravel.ListenAtDispatch(func(context.Context, backup.BackupHasFailed) error { failures++; return nil }))
	write(t, filepath.Join(root, "source", "file"), "value")
	ctx := client.Context()
	service := backup.From(ctx)
	lock := cache.Lock("spatie.backup", time.Hour)
	if ok, err := lock.Acquire(ctx); !ok || err != nil {
		t.Fatalf("lock = %v %v", ok, err)
	}
	if _, err := service.Run(ctx, backup.RunOptions{Isolated: true}); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("isolated run beside a command = %v", err)
	}
	if err := service.Clean(ctx, backup.CleanOptions{Isolated: true}); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("isolated cleanup beside a command = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "destination")); !os.IsNotExist(err) || failures != 0 {
		t.Fatalf("a busy run wrote a backup or failed: %v, %d failures", err, failures)
	}
	if _, err := lock.Release(ctx); err != nil {
		t.Fatal(err)
	}
	report, err := service.Run(ctx, backup.RunOptions{Isolated: true})
	if err != nil || !reflect.DeepEqual(report.Destinations, []string{"local"}) {
		t.Fatalf("isolated run = %+v, %v", report, err)
	}
	if ok, err := lock.Acquire(ctx); !ok || err != nil {
		t.Fatalf("run did not release lock: %v %v", ok, err)
	}
	lock.Release(ctx)
}

func TestCommandsPropagateBusyErrorsFromCustomOperations(t *testing.T) {
	client, _ := newApp(t, func(cfg *backup.Config) {
		cfg.Run = func(context.Context, *backup.Service, backup.RunOptions) (backup.Report, error) {
			return backup.Report{}, fmt.Errorf("custom backup: %w", backup.ErrBusy)
		}
		cfg.Clean = func(context.Context, *backup.Service, bool) error {
			return fmt.Errorf("custom cleanup: %w", backup.ErrBusy)
		}
	})
	for _, command := range []string{"backup:run", "backup:clean"} {
		for _, flags := range []string{"", " --isolated"} {
			client.Command(command + flags).AssertFailed()
		}
	}
}

func TestIsolatedOperationsHoldTheLockAcrossRetriesAndReleaseOnFailure(t *testing.T) {
	for _, operation := range []string{"run", "clean"} {
		for _, canceled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/canceled=%v", operation, canceled), func(t *testing.T) {
				entered := make(chan struct{})
				release := make(chan struct{})
				failure := errors.New("operation failed")
				attempts := 0
				run := func(ctx context.Context) error {
					attempts++
					if attempts == 1 {
						close(entered)
						select {
						case <-release:
						case <-ctx.Done():
							return ctx.Err()
						}
					}
					if _, err := backup.From(ctx).Run(ctx, backup.RunOptions{Isolated: true}); !errors.Is(err, backup.ErrBusy) {
						return fmt.Errorf("retry lost lock: %v", err)
					}
					return failure
				}
				client, _ := newApp(t, func(cfg *backup.Config) {
					cfg.Run = func(ctx context.Context, _ *backup.Service, _ backup.RunOptions) (backup.Report, error) {
						return backup.Report{}, run(ctx)
					}
					cfg.Clean = func(ctx context.Context, _ *backup.Service, _ bool) error { return run(ctx) }
				})
				ctx, cancel := context.WithTimeout(client.Context(), 5*time.Second)
				defer cancel()
				done := make(chan error, 1)
				go func() {
					if operation == "run" {
						_, err := backup.From(ctx).Run(ctx, backup.RunOptions{Isolated: true, Tries: 2})
						done <- err
						return
					}
					done <- backup.From(ctx).Clean(ctx, backup.CleanOptions{Isolated: true, Tries: 2})
				}()
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal("operation did not acquire lock")
				}
				if _, err := backup.From(ctx).Run(ctx, backup.RunOptions{Isolated: true}); !errors.Is(err, backup.ErrBusy) {
					t.Errorf("concurrent run = %v", err)
				}
				if err := backup.From(ctx).Clean(ctx, backup.CleanOptions{Isolated: true}); !errors.Is(err, backup.ErrBusy) {
					t.Errorf("concurrent cleanup = %v", err)
				}
				client.Command("backup:run --isolated").AssertSuccessful().AssertOutputContains("already running")
				want, wantAttempts := failure, 2
				if canceled {
					cancel()
					want, wantAttempts = context.Canceled, 1
				} else {
					close(release)
				}
				if err := <-done; !errors.Is(err, want) || attempts != wantAttempts {
					t.Fatalf("operation = %v after %d attempts, want %v after %d", err, attempts, want, wantAttempts)
				}
				lock := cache.Lock("spatie.backup", time.Hour)
				if ok, err := lock.Acquire(client.Context()); !ok || err != nil {
					t.Fatalf("operation did not release lock: %v %v", ok, err)
				}
				lock.Release(client.Context())
			})
		}
	}
}
