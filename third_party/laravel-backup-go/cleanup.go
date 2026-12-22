package backup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
)

// Backup describes a stored archive. Lists are always newest first.
type Backup struct {
	Path string    `json:"path"`
	Date time.Time `json:"date"`
	Size int64     `json:"size"`
}

// Destination is a named backup directory on one storage disk.
type Destination struct {
	Name     string
	DiskName string
	Disk     Disk
}

func (d Destination) Backups(ctx context.Context) ([]Backup, error) {
	var backups []Backup
	for name, err := range d.Disk.AllFiles(ctx, d.Name) {
		if err != nil {
			return nil, err
		}
		metadata, err := d.Disk.Stat(ctx, name)
		if err != nil {
			return nil, err
		}
		if !strings.HasSuffix(strings.ToLower(name), ".zip") && !slices.Contains([]string{"application/zip", "application/x-zip", "application/x-gzip"}, metadata.ContentType) {
			continue
		}
		stamp, err := time.ParseInLocation("2006-01-02-15-04-05.zip", path.Base(name), date.Now(ctx).Location())
		if err != nil {
			stamp = metadata.LastModified
		}
		backups = append(backups, Backup{Path: name, Date: stamp, Size: metadata.Size})
	}
	slices.SortFunc(backups, func(a, b Backup) int {
		if value := b.Date.Compare(a.Date); value != 0 {
			return value
		}
		return strings.Compare(a.Path, b.Path)
	})
	return backups, nil
}

// CleanupStrategy returns archive paths to delete. Custom implementations may
// choose a different policy, including deleting the newest backup.
type CleanupStrategy interface {
	Delete(context.Context, []Backup) ([]string, error)
}

type CleanupStrategyFunc func(context.Context, []Backup) ([]string, error)

func (f CleanupStrategyFunc) Delete(ctx context.Context, backups []Backup) ([]string, error) {
	return f(ctx, backups)
}

// Retention uses consecutive age bands, not overlapping periods. MaxBytes nil
// disables the quota. The newest backup is always protected.
type Retention struct {
	AllDays       int
	DailyDays     int
	WeeklyWeeks   int
	MonthlyMonths int
	YearlyYears   int
	MaxBytes      *int64
}

func DefaultRetention() Retention {
	maximum := int64(5000 * 1024 * 1024)
	return Retention{AllDays: 7, DailyDays: 16, WeeklyWeeks: 8, MonthlyMonths: 4, YearlyYears: 2, MaxBytes: &maximum}
}

func (r Retention) validate() error {
	if r.AllDays < 0 || r.DailyDays < 0 || r.WeeklyWeeks < 0 || r.MonthlyMonths < 0 || r.YearlyYears < 0 || (r.MaxBytes != nil && *r.MaxBytes < 0) {
		return fmt.Errorf("%w: negative retention value", ErrInvalidConfig)
	}
	return nil
}

func (r Retention) Delete(ctx context.Context, backups []Backup) ([]string, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	backups = slices.Clone(backups)
	slices.SortFunc(backups, func(a, b Backup) int { return b.Date.Compare(a.Date) })
	now := date.Now(ctx)
	all := now.AddDate(0, 0, -r.AllDays)
	daily := all.AddDate(0, 0, -r.DailyDays)
	weekly := daily.AddDate(0, 0, -7*r.WeeklyWeeks)
	monthly := date.AddMonths(weekly, -r.MonthlyMonths)
	yearly := date.AddYears(monthly, -r.YearlyYears)
	seen := map[string]bool{}
	remove := map[string]bool{}
	var total int64
	for i, backup := range backups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if i == 0 || !backup.Date.Before(all) {
			total += backup.Size
			continue
		}
		var key string
		switch {
		case !backup.Date.Before(daily):
			key = "d" + backup.Date.In(now.Location()).Format("2006-01-02")
		case !backup.Date.Before(weekly):
			year, week := backup.Date.In(now.Location()).ISOWeek()
			key = fmt.Sprintf("w%d-%d", year, week)
		case !backup.Date.Before(monthly):
			key = "m" + backup.Date.In(now.Location()).Format("2006-01")
		case !backup.Date.Before(yearly):
			key = "y" + backup.Date.In(now.Location()).Format("2006")
		default:
			remove[backup.Path] = true
			continue
		}
		if seen[key] {
			remove[backup.Path] = true
		} else {
			seen[key] = true
			total += backup.Size
		}
	}
	if r.MaxBytes != nil {
		for i := len(backups) - 1; i > 0 && total > *r.MaxBytes; i-- {
			if !remove[backups[i].Path] {
				remove[backups[i].Path] = true
				total -= backups[i].Size
			}
		}
	}
	var deleted []string
	for _, backup := range backups {
		if remove[backup.Path] {
			deleted = append(deleted, backup.Path)
		}
	}
	return deleted, nil
}

// CleanOptions controls one cleanup operation.
type CleanOptions struct {
	Profile              string
	DisableNotifications bool
	Tries                int
	// Isolated takes the lock that --isolated takes, returning ErrBusy while another operation holds it.
	Isolated bool
}

func (s *Service) Clean(ctx context.Context, options CleanOptions) error {
	active, err := s.configured(ctx, options.Profile)
	if err != nil {
		return err
	}
	if options.Tries < 0 {
		return fmt.Errorf("%w: negative tries", ErrInvalidConfig)
	}
	tries := active.config.CleanupTries
	if options.Tries > 0 {
		tries = options.Tries
	}
	return isolate(ctx, options.Isolated, func(ctx context.Context) error {
		return retry(ctx, tries, active.config.CleanupRetryDelay, func() error {
			if active.config.Clean != nil {
				return active.config.Clean(ctx, active, options.DisableNotifications)
			}
			return active.clean(ctx, options.DisableNotifications)
		})
	})
}

func (s *Service) clean(ctx context.Context, quiet bool) error {
	for _, name := range s.config.Disks {
		err := func() error {
			disk, err := s.config.ResolveDisk(ctx, name)
			if err != nil {
				return err
			}
			backups, err := (Destination{Name: s.config.Name, DiskName: name, Disk: disk}).Backups(ctx)
			if err != nil {
				return err
			}
			deleted, err := s.config.Strategy.Delete(ctx, backups)
			if err != nil {
				return err
			}
			allowed := map[string]bool{}
			for _, backup := range backups {
				allowed[backup.Path] = true
			}
			for _, file := range deleted {
				if !allowed[file] {
					return fmt.Errorf("%w: cleanup selected a path outside the backup listing", ErrInvalidConfig)
				}
				if err := disk.Delete(ctx, file); err != nil {
					return err
				}
			}
			return nil
		}()
		if err != nil {
			return errors.Join(err, s.emit(ctx, CleanupHasFailed{Err: err, DiskName: name, BackupName: s.config.Name}, quiet))
		}
		if err := s.emit(ctx, CleanupWasSuccessful{DiskName: name, BackupName: s.config.Name}, quiet); err != nil {
			return err
		}
	}
	return nil
}
