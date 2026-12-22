package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
)

type Monitor struct {
	Name   string
	Disks  []string
	Checks []HealthCheck
}

// HealthCheck receives a reachable destination and its newest-first listing.
// Return an error when unhealthy. A failed listing skips all checks.
type HealthCheck interface {
	Check(context.Context, Destination, []Backup) error
}

type HealthCheckFunc func(context.Context, Destination, []Backup) error

func (f HealthCheckFunc) Check(ctx context.Context, d Destination, backups []Backup) error {
	return f(ctx, d, backups)
}

type MaximumAge time.Duration

func (age MaximumAge) Check(ctx context.Context, _ Destination, backups []Backup) error {
	if len(backups) == 0 {
		return errors.New("no backups present")
	}
	if !backups[0].Date.After(date.Now(ctx).Add(-time.Duration(age))) {
		return fmt.Errorf("newest backup is too old: %s", backups[0].Date.Format(time.RFC3339))
	}
	return nil
}

type MaximumStorage int64

func (maximum MaximumStorage) Check(_ context.Context, _ Destination, backups []Backup) error {
	var total int64
	for _, backup := range backups {
		total += backup.Size
	}
	if total > int64(maximum) {
		return fmt.Errorf("backups use %d bytes, limit is %d", total, maximum)
	}
	return nil
}

type Failure struct {
	Check   string `json:"check"`
	Message string `json:"message"`
}
type Status struct {
	Name      string    `json:"name"`
	Disk      string    `json:"disk"`
	Reachable bool      `json:"reachable"`
	Backups   []Backup  `json:"backups"`
	Failures  []Failure `json:"failures"`
}

func (s Status) Healthy() bool { return s.Reachable && len(s.Failures) == 0 }

// Statuses lists and checks backups without sending notifications.
func (s *Service) Statuses(ctx context.Context, profile string) ([]Status, error) {
	active, err := s.configured(ctx, profile)
	if err != nil {
		return nil, err
	}
	return active.statuses(ctx)
}

// Disk resolves the named disk as the profile's backups, cleanups and monitor
// do, to read or delete an archive that Statuses lists.
func (s *Service) Disk(ctx context.Context, profile, name string) (Disk, error) {
	active, err := s.configured(ctx, profile)
	if err != nil {
		return nil, err
	}
	return active.config.ResolveDisk(ctx, name)
}

func (s *Service) statuses(ctx context.Context) ([]Status, error) {
	var statuses []Status
	for _, monitor := range s.config.Monitors {
		if !logicalPath(monitor.Name) {
			return nil, fmt.Errorf("%w: unsafe monitor name", ErrInvalidConfig)
		}
		for _, name := range monitor.Disks {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			status := Status{Name: monitor.Name, Disk: name}
			disk, err := s.config.ResolveDisk(ctx, name)
			destination := Destination{Name: monitor.Name, DiskName: name, Disk: disk}
			if err == nil {
				status.Backups, err = destination.Backups(ctx)
			}
			if err != nil {
				status.Failures = append(status.Failures, Failure{Check: "IsReachable", Message: err.Error()})
			} else {
				status.Reachable = true
				for _, check := range monitor.Checks {
					if err := check.Check(ctx, destination, status.Backups); err != nil {
						status.Failures = append(status.Failures, Failure{Check: fmt.Sprintf("%T", check), Message: err.Error()})
					}
				}
			}
			statuses = append(statuses, status)
		}
	}
	return statuses, nil
}

func (s *Service) Monitor(ctx context.Context, profile string, quiet bool) ([]Status, error) {
	active, err := s.configured(ctx, profile)
	if err != nil {
		return nil, err
	}
	statuses, err := active.statuses(ctx)
	if err != nil {
		return nil, err
	}
	var failures []error
	for _, status := range statuses {
		var err error
		if status.Healthy() {
			err = active.emit(ctx, HealthyBackupWasFound{DiskName: status.Disk, BackupName: status.Name}, quiet)
		} else {
			failures = append(failures, ErrUnhealthy)
			err = active.emit(ctx, UnhealthyBackupWasFound{DiskName: status.Disk, BackupName: status.Name, Failures: status.Failures}, quiet)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return statuses, errors.Join(failures...)
}
