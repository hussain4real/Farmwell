// Package backup backs up application files and databases with Laravel Go.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/storage"
)

var (
	ErrInvalidConfig = errors.New("backup: invalid configuration")
	ErrNoFiles       = errors.New("backup: no files to back up")
	ErrUnhealthy     = errors.New("backup: unhealthy destinations")
	ErrBusy          = errors.New("backup: another backup operation holds the lock")
)

// Disk is the storage boundary shared by backup, cleanup and monitoring.
// Laravel's *storage.Disk implements it, including S3 and Cloud disks.
type Disk interface {
	WriteStream(context.Context, string, io.Reader) error
	AllFiles(context.Context, string) iter.Seq2[string, error]
	Stat(context.Context, string) (storage.Metadata, error)
	Delete(context.Context, string) error
}

// Database is a named dump source. Filename includes the driver and extension.
type Database struct {
	Connection string
	Filename   string
	Dump       func(context.Context, string) error
}

// Config contains backup, cleanup and monitoring settings. Nil source slices
// inherit application defaults. Empty non-nil slices disable those sources.
type Config struct {
	Name               string
	Files              FileSelection
	Databases          []string
	Disks              []string
	TemporaryDirectory string
	FilenamePrefix     string
	ContinueOnFailure  bool
	VerifyBackup       bool
	Archive            ZIP
	Tries              int
	RetryDelay         time.Duration
	CleanupTries       int
	CleanupRetryDelay  time.Duration
	Retention          Retention
	Strategy           CleanupStrategy
	Monitors           []Monitor
	Notifications      NotificationConfig
	Logger             *slog.Logger
	ResolveDisk        func(context.Context, string) (Disk, error)
	ResolveDatabase    func(context.Context, string) (Database, error)
	Dump               DumpConfig
	// Profiles replaces PHP's alternate configuration files with typed callbacks.
	Profiles map[string]func(*Config)
	// Run and Clean replace the PHP jobs at their actual execution boundary.
	Run   func(context.Context, *Service, RunOptions) (Report, error)
	Clean func(context.Context, *Service, bool) error
}

// Package installs app-scoped services and the four backup commands.
type Package struct{ configure []func(*Config) }

func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Name: env.String("BACKUP_NAME", ""), Disks: []string{"local"},
		Tries: env.Int("BACKUP_TRIES", 1), CleanupTries: 1,
		VerifyBackup:      env.Bool("BACKUP_VERIFY", false),
		ContinueOnFailure: env.Bool("BACKUP_CONTINUE_ON_FAILURE", false),
		Archive:           ZIP{CompressionLevel: 9, Password: env.String("BACKUP_ARCHIVE_PASSWORD", ""), Encryption: AES256},
		Retention:         DefaultRetention(),
		Notifications:     NotificationConfig{MailTo: env.String("BACKUP_MAIL_TO", "")},
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	service := &Service{config: cfg}
	app.Services(service)
	app.Commands(&command{operation: "run"}, &command{operation: "clean"}, &command{operation: "monitor"}, &command{operation: "list"})
	app.NotificationChannels(WebhookChannel, DiscordChannel)
	return nil
}

// Service is immutable after registration. Each operation resolves final
// application settings, so later application configuration is respected.
type Service struct{ config Config }

func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

func (s *Service) configured(ctx context.Context, profile string) (*Service, error) {
	cfg := s.config
	cfg.Files.Include = slices.Clone(cfg.Files.Include)
	cfg.Files.Exclude = slices.Clone(cfg.Files.Exclude)
	cfg.Databases = slices.Clone(cfg.Databases)
	cfg.Disks = slices.Clone(cfg.Disks)
	cfg.Monitors = slices.Clone(cfg.Monitors)
	for i := range cfg.Monitors {
		cfg.Monitors[i].Disks = slices.Clone(cfg.Monitors[i].Disks)
		cfg.Monitors[i].Checks = slices.Clone(cfg.Monitors[i].Checks)
	}
	cfg.Profiles = maps.Clone(cfg.Profiles)
	cfg.Notifications.Channels = maps.Clone(cfg.Notifications.Channels)
	for name, channels := range cfg.Notifications.Channels {
		cfg.Notifications.Channels[name] = slices.Clone(channels)
	}
	if cfg.Retention.MaxBytes != nil {
		maximum := *cfg.Retention.MaxBytes
		cfg.Retention.MaxBytes = &maximum
	}
	app := config.From(ctx)
	if cfg.Name == "" {
		cfg.Name = app.App.Name
	}
	if cfg.Files.Include == nil {
		cfg.Files.Include = []string{app.App.BasePath}
	}
	if cfg.Files.Exclude == nil {
		cfg.Files.Exclude = []string{"vendor", "node_modules", "storage/framework"}
	}
	if cfg.Databases == nil {
		cfg.Databases = []string{}
		if app.Database.Default != "" {
			cfg.Databases = []string{app.Database.Default}
		} else if app.Database.URL != "" {
			cfg.Databases = []string{"default"}
		}
	}
	if cfg.TemporaryDirectory == "" {
		cfg.TemporaryDirectory = app.App.StoragePath("app", "backup-temp")
	}
	if profile != "" {
		change, ok := cfg.Profiles[profile]
		if !ok {
			return nil, fmt.Errorf("%w: unknown profile %q", ErrInvalidConfig, profile)
		}
		change(&cfg)
	}
	if cfg.Monitors == nil {
		cfg.Monitors = []Monitor{{Name: cfg.Name, Disks: slices.Clone(cfg.Disks), Checks: []HealthCheck{MaximumAge(24 * time.Hour), MaximumStorage(5000 * 1024 * 1024)}}}
	}
	if cfg.ResolveDisk == nil {
		cfg.ResolveDisk = func(ctx context.Context, name string) (Disk, error) {
			if _, ok := config.From(ctx).Filesystems.Disks[name]; !ok {
				return nil, fmt.Errorf("backup: unknown disk %q", name)
			}
			return storage.From(ctx).Disk(name), nil
		}
	}
	if cfg.ResolveDatabase == nil {
		cfg.ResolveDatabase = cfg.Dump.resolve
	}
	if cfg.Strategy == nil {
		cfg.Strategy = cfg.Retention
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	cfg.Files.Include = absolutePaths(app.App.BasePath, cfg.Files.Include)
	cfg.Files.Exclude = absolutePaths(app.App.BasePath, cfg.Files.Exclude)
	if cfg.Files.RelativePath != "" {
		cfg.Files.RelativePath = absolute(app.App.BasePath, cfg.Files.RelativePath)
	}
	cfg.TemporaryDirectory = absolute(app.App.BasePath, cfg.TemporaryDirectory)
	return &Service{config: cfg}, nil
}

func (c Config) validate() error {
	if c.Tries < 1 || c.CleanupTries < 1 || c.RetryDelay < 0 || c.CleanupRetryDelay < 0 {
		return fmt.Errorf("%w: tries must be positive and delays nonnegative", ErrInvalidConfig)
	}
	if c.Name != "" && !logicalPath(c.Name) {
		return fmt.Errorf("%w: unsafe backup name", ErrInvalidConfig)
	}
	if err := c.Retention.validate(); err != nil {
		return err
	}
	return c.Archive.validate()
}

func absolute(base, name string) string {
	if !filepath.IsAbs(name) {
		name = filepath.Join(base, name)
	}
	value, _ := filepath.Abs(name)
	return value
}

func absolutePaths(base string, paths []string) []string {
	result := make([]string, len(paths))
	for i, name := range paths {
		result[i] = absolute(base, name)
	}
	return result
}

func logicalPath(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, "\\\x00") && !path.IsAbs(name) && path.Clean(name) == name && !strings.HasPrefix(name, "../") && name != ".." && !strings.Contains(name, ":")
}

// RunOptions controls a single backup without mutating application state.
type RunOptions struct {
	OnlyDB               bool
	OnlyFiles            bool
	DBNames              []string
	OnlyToDisk           string
	Filename             string
	FilenameSuffix       string
	Exclude              []string
	DestinationPath      string
	DisableNotifications bool
	Timeout              time.Duration
	Tries                int
	Profile              string
	// Isolated takes the lock that --isolated takes, returning ErrBusy while another operation holds it.
	Isolated bool
}

type Report struct {
	Filename     string   `json:"filename"`
	Files        int      `json:"files"`
	Size         int64    `json:"size"`
	Destinations []string `json:"destinations"`
}

// Run creates one archive and streams it to the configured disks.
func (s *Service) Run(ctx context.Context, options RunOptions) (Report, error) {
	active, err := s.configured(ctx, options.Profile)
	if err != nil {
		return Report{}, err
	}
	if options.OnlyDB && options.OnlyFiles {
		return Report{}, fmt.Errorf("%w: only-db and only-files cannot be combined", ErrInvalidConfig)
	}
	if options.Timeout < 0 || options.Tries < 0 {
		return Report{}, fmt.Errorf("%w: negative timeout or tries", ErrInvalidConfig)
	}
	if options.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, options.Timeout)
		defer cancel()
	}
	tries := active.config.Tries
	if options.Tries > 0 {
		tries = options.Tries
	}
	var report Report
	err = isolate(ctx, options.Isolated, func(ctx context.Context) error {
		err := retry(ctx, tries, active.config.RetryDelay, func() error {
			var failure error
			if active.config.Run != nil {
				report, failure = active.config.Run(ctx, active, options)
			} else {
				report, failure = active.run(ctx, options)
			}
			return failure
		})
		if err != nil {
			err = errors.Join(err, active.emit(ctx, BackupHasFailed{Err: err, BackupName: active.config.Name}, options.DisableNotifications))
		}
		return err
	})
	return report, err
}

// One lock covers every backup operation, so a backup and a cleanup never run at once.
func isolate(ctx context.Context, isolated bool, operate func(context.Context) error) error {
	if !isolated {
		return operate(ctx)
	}
	acquired, err := cache.Lock("spatie.backup", 24*time.Hour).Run(ctx, operate)
	if err == nil && !acquired {
		return ErrBusy
	}
	return err
}

func (s *Service) run(ctx context.Context, options RunOptions) (Report, error) {
	cfg := s.config
	name := cfg.Name
	if options.DestinationPath != "" {
		name = options.DestinationPath
	}
	if !logicalPath(name) {
		return Report{}, fmt.Errorf("%w: unsafe destination path", ErrInvalidConfig)
	}
	disks := cfg.Disks
	if options.OnlyToDisk != "" {
		if !slices.Contains(disks, options.OnlyToDisk) {
			return Report{}, fmt.Errorf("%w: disk is not a backup destination", ErrInvalidConfig)
		}
		disks = []string{options.OnlyToDisk}
	}
	if len(disks) == 0 {
		return Report{}, fmt.Errorf("%w: no destinations specified", ErrInvalidConfig)
	}
	filename := options.Filename
	if filename == "" {
		filename = date.Now(ctx).Format("2006-01-02-15-04-05") + ".zip"
	}
	if options.FilenameSuffix != "" {
		ext := path.Ext(filename)
		filename = strings.TrimSuffix(filename, ext) + "-" + options.FilenameSuffix + ext
	}
	filename = cfg.FilenamePrefix + filename
	if !logicalPath(filename) || strings.Contains(filename, "/") {
		return Report{}, fmt.Errorf("%w: filename must be a safe basename", ErrInvalidConfig)
	}
	if err := os.MkdirAll(cfg.TemporaryDirectory, 0700); err != nil {
		return Report{}, err
	}
	temp, err := os.MkdirTemp(cfg.TemporaryDirectory, "run-")
	if err != nil {
		return Report{}, err
	}
	defer os.RemoveAll(temp)
	manifest := &Manifest{Root: temp}
	if !options.OnlyFiles {
		seen := map[string]bool{}
		for _, connection := range cfg.Databases {
			if len(options.DBNames) > 0 && !slices.Contains(options.DBNames, connection) {
				continue
			}
			database, err := cfg.ResolveDatabase(ctx, connection)
			if err != nil {
				return Report{}, err
			}
			if err := s.emit(ctx, DumpingDatabase{Database: &database}, true); err != nil {
				return Report{}, err
			}
			if !logicalPath(database.Filename) || strings.Contains(database.Filename, "/") || seen[database.Filename] || database.Dump == nil {
				return Report{}, fmt.Errorf("%w: missing dump function or unsafe or duplicate dump filename", ErrInvalidConfig)
			}
			seen[database.Filename] = true
			folder := filepath.Join(temp, "db-dumps")
			if err := os.MkdirAll(folder, 0700); err != nil {
				return Report{}, err
			}
			file := filepath.Join(folder, database.Filename)
			if err := database.Dump(ctx, file); err != nil {
				return Report{}, fmt.Errorf("dump %q: %w", connection, err)
			}
			manifest.Add(file)
		}
	}
	if !options.OnlyDB {
		selection := cfg.Files
		selection.Exclude = slices.Concat(selection.Exclude, absolutePaths(config.From(ctx).App.BasePath, options.Exclude), []string{cfg.TemporaryDirectory})
		for _, disk := range disks {
			if local, ok := config.From(ctx).Filesystems.Disks[disk].(config.LocalDisk); ok {
				selection.Exclude = append(selection.Exclude, filepath.Join(absolute(config.From(ctx).App.BasePath, local.Root), filepath.FromSlash(name)))
			}
		}
		files, err := selection.Select(ctx)
		if err != nil {
			return Report{}, err
		}
		manifest.Add(files...)
	}
	if err := s.emit(ctx, BackupManifestWasCreated{Manifest: manifest}, true); err != nil {
		return Report{}, err
	}
	if len(manifest.Files) == 0 {
		return Report{}, ErrNoFiles
	}
	archive := filepath.Join(temp, filename)
	if err := cfg.Archive.Create(ctx, archive, manifest, cfg.Files.RelativePath); err != nil {
		return Report{}, err
	}
	if err := s.emit(ctx, BackupZipWasCreated{Path: archive}, true); err != nil {
		return Report{}, err
	}
	if cfg.VerifyBackup {
		if err := cfg.Archive.Verify(ctx, archive, len(manifest.Files)); err != nil {
			return Report{}, err
		}
	}
	info, err := os.Stat(archive)
	if err != nil {
		return Report{}, err
	}
	report := Report{Filename: path.Join(name, filename), Files: len(manifest.Files), Size: info.Size()}
	var failures []error
	for _, diskName := range disks {
		err := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			disk, err := cfg.ResolveDisk(ctx, diskName)
			if err != nil {
				return err
			}
			file, err := os.Open(archive)
			if err != nil {
				return err
			}
			defer file.Close()
			return disk.WriteStream(ctx, report.Filename, file)
		}()
		if err != nil {
			failure := fmt.Errorf("backup destination %q: %w", diskName, err)
			if !cfg.ContinueOnFailure {
				return report, failure
			}
			failures = append(failures, failure)
			if err := s.emit(ctx, BackupHasFailed{Err: failure, DiskName: diskName, BackupName: name}, options.DisableNotifications); err != nil {
				return report, err
			}
			continue
		}
		report.Destinations = append(report.Destinations, diskName)
		if err := s.emit(ctx, BackupWasSuccessful{DiskName: diskName, BackupName: name}, options.DisableNotifications); err != nil {
			return report, err
		}
	}
	if len(report.Destinations) == 0 {
		return report, errors.Join(failures...)
	}
	return report, nil
}

func retry(ctx context.Context, tries int, delay time.Duration, run func() error) error {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := run()
		if err == nil || attempt+1 == tries || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
