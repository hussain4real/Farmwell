package commands

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	nativeSessionsMigration = "0001_01_01_000001_create_sessions_table"
)

var legacyPHPMigrationMarkers = []string{
	"0001_01_01_000001_create_cache_table",
	"0001_01_01_000002_create_jobs_table",
	"2026_05_31_033145_create_permission_tables",
	"2026_05_31_033335_create_team_settings_table",
	"2026_05_31_034659_add_teams_fields",
	"2026_05_31_115345_create_media_table",
}

// OpsCheckNativeSchema verifies the connected database does not contain legacy PHP migration history
// before running fresh Laravel Go native migrations.
type OpsCheckNativeSchema struct{}

func (*OpsCheckNativeSchema) Name() string { return "ops:check-native-schema" }
func (*OpsCheckNativeSchema) Description() string {
	return "Fail fast if the database contains legacy PHP Laravel migration history"
}

func (*OpsCheckNativeSchema) Run(ctx context.Context, c *console.Console) error {
	if err := CheckNativeSchema(ctx); err != nil {
		return err
	}
	c.Info("Database schema check passed: ready for Laravel Go native migrations.")
	return nil
}

// CheckNativeSchema returns an error if the migrations table contains legacy PHP migration entries
// without the native Laravel Go sessions migration marker.
func CheckNativeSchema(ctx context.Context) error {
	hasTable, err := schema.HasTable(ctx, "migrations")
	if err != nil {
		return err
	}
	if !hasTable {
		return nil
	}

	seen, err := db.Table("migrations").Pluck[string](ctx, "migration")
	if err != nil {
		// Laravel Go's migrations table uses column "name"; check that if "migration" is absent.
		nativeSeen, nativeErr := db.Table("migrations").Pluck[string](ctx, "name")
		if nativeErr != nil {
			return err
		}
		seen = nativeSeen
	}

	if slices.Contains(seen, nativeSessionsMigration) {
		return nil
	}
	for _, legacy := range legacyPHPMigrationMarkers {
		if slices.Contains(seen, legacy) {
			return fmt.Errorf(
				"legacy PHP migration history detected (%q); run ops:upgrade-php-schema --force --no-interaction to upgrade in place (preserving data) before running migrate --force --no-interaction",
				legacy,
			)
		}
	}

	return nil
}
