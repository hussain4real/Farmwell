package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"flag"
	"fmt"
	"mime"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/session"

	"app/actions/teams"
	"app/database/migrations"
)

const (
	nativePermissionMigration   = "2026_12_02_000000_create_permission_tables"
	nativeMediaCreateMigration  = "2026_12_02_000000_create_media_table"
	nativeMediaUpgradeMigration = "2026_12_03_000000_native_media_model"
	defaultPermissionGuard      = "web"
	defaultMediaDisk            = "farmwell_private"
	defaultAssistantAgent       = "farmwell-assistant"
	legacyAssistantAgentClass   = `App\Ai\Agents\FarmwellAssistant`
)

var morphSubjectTables = []string{
	"approval_requests",
	"investor_comments",
	"audit_events",
}

var domainJSONObjectColumns = []struct {
	table  string
	column string
}{
	{table: "workspace_notifications", column: "context"},
	{table: "team_settings", column: "value"},
	{table: "users", column: "notification_preferences"},
	{table: "ai_usage_events", column: "metadata"},
	{table: "whatsapp_assistant_sessions", column: "workspace_conversations"},
	{table: "whatsapp_intakes", column: "ai_triage"},
	{table: "approval_requests", column: "ai_risk_assessment"},
	{table: "health_events", column: "ai_assessment"},
	{table: "production_logs", column: "metrics"},
	{table: "audit_events", column: "old_values"},
	{table: "audit_events", column: "new_values"},
	{table: "audit_events", column: "metadata"},
	{table: "ai_summaries", column: "source_records"},
	{table: "ai_summaries", column: "generation_context"},
	{table: "ai_summaries", column: "guardrail_report"},
	{table: "production_plan_changes", column: "old_values"},
	{table: "production_plan_changes", column: "new_values"},
	{table: "report_artifacts", column: "filters"},
}

var rlsTables = []struct {
	name         string
	revokePublic bool
}{
	{name: "push_subscriptions", revokePublic: true},
	{name: "workspace_notifications", revokePublic: true},
	{name: "notification_deliveries", revokePublic: true},
	{name: "whatsapp_assistant_sessions", revokePublic: false},
	{name: "whatsapp_inbound_events", revokePublic: false},
	{name: "whatsapp_assistant_link_codes", revokePublic: false},
}

// UpgradePHPSchemaOptions controls execution mode for UpgradePHPSchemaToNative.
type UpgradePHPSchemaOptions struct {
	DryRun bool
	Force  bool
}

// UpgradePHPSchemaResult summarizes the inspection or cutover outcome.
type UpgradePHPSchemaResult struct {
	FreshDatabase                bool `json:"fresh_database"`
	AlreadyNative                bool `json:"already_native"`
	PermissionsMigrated          int  `json:"permissions_migrated"`
	RolesMigrated                int  `json:"roles_migrated"`
	RolePermissionsMigrated      int  `json:"role_permissions_migrated"`
	ModelRolesMigrated           int  `json:"model_roles_migrated"`
	ModelPermissionsMigrated     int  `json:"model_permissions_migrated"`
	MediaMigrated                int  `json:"media_migrated"`
	ConversationsMigrated        int  `json:"conversations_migrated"`
	ConversationMessagesMigrated int  `json:"conversation_messages_migrated"`
	MorphTypesNormalized         int  `json:"morph_types_normalized"`
	JSONObjectsNormalized        int  `json:"json_objects_normalized"`
	TwoFactorReencrypted         int  `json:"two_factor_reencrypted"`
	LegacyPasskeysRemoved        int  `json:"legacy_passkeys_removed"`
	NativeMigrationsRecorded     int  `json:"native_migrations_recorded"`
}

// OpsUpgradePHPSchema performs a one-time in-place upgrade from the legacy PHP Laravel 13
// database schema to the native Laravel Go v0.5.0 schema while preserving business data.
type OpsUpgradePHPSchema struct {
	dryRun bool
	force  bool
}

func (*OpsUpgradePHPSchema) Name() string { return "ops:upgrade-php-schema" }
func (*OpsUpgradePHPSchema) Description() string {
	return "One-time upgrade of a legacy PHP Laravel 13 database schema to native Laravel Go v0.5.0 while preserving data"
}

func (cmd *OpsUpgradePHPSchema) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Inspect legacy data and validate decryption without modifying the database")
	flags.BoolVar(&cmd.force, "force", false, "Apply the one-time in-place upgrade to native Laravel Go schemas")
}

func (cmd *OpsUpgradePHPSchema) Run(ctx context.Context, c *console.Console) error {
	if !cmd.dryRun && !cmd.force {
		return fmt.Errorf("refusing to mutate database without --force (use --dry-run to inspect first)")
	}

	res, err := UpgradePHPSchemaToNative(ctx, UpgradePHPSchemaOptions{
		DryRun: cmd.dryRun,
		Force:  cmd.force,
	})
	if err != nil {
		return err
	}

	switch {
	case res.FreshDatabase:
		c.Info("Fresh database detected (no migrations table); run migrate --force --no-interaction.")
		return nil
	case res.AlreadyNative:
		c.Info("Database is already on native Laravel Go schema; nothing to do.")
		return nil
	}

	mode := "Upgraded"
	if cmd.dryRun {
		mode = "Dry-run verified"
	}
	c.Successf(
		"%s schema cutover: permissions=%d roles=%d role_permissions=%d model_roles=%d model_permissions=%d media=%d conversations=%d messages=%d morphs=%d json_objects=%d 2fa=%d legacy_passkeys_removed=%d native_migrations=%d.",
		mode,
		res.PermissionsMigrated,
		res.RolesMigrated,
		res.RolePermissionsMigrated,
		res.ModelRolesMigrated,
		res.ModelPermissionsMigrated,
		res.MediaMigrated,
		res.ConversationsMigrated,
		res.ConversationMessagesMigrated,
		res.MorphTypesNormalized,
		res.JSONObjectsNormalized,
		res.TwoFactorReencrypted,
		res.LegacyPasskeysRemoved,
		res.NativeMigrationsRecorded,
	)
	return nil
}

// UpgradePHPSchemaToNative inspects or performs the one-time in-place cutover from legacy PHP
// Laravel 13 tables to 100% native Laravel Go v0.5.0 tables.
func UpgradePHPSchemaToNative(ctx context.Context, opts UpgradePHPSchemaOptions) (UpgradePHPSchemaResult, error) {
	if !opts.DryRun && !opts.Force {
		return UpgradePHPSchemaResult{}, fmt.Errorf("ops:upgrade-php-schema requires either --dry-run or --force")
	}

	hasMigrations, err := schema.HasTable(ctx, "migrations")
	if err != nil {
		return UpgradePHPSchemaResult{}, err
	}
	if !hasMigrations {
		return UpgradePHPSchemaResult{FreshDatabase: true}, nil
	}

	seen, err := db.Table("migrations").Pluck[string](ctx, "migration")
	if err != nil {
		return UpgradePHPSchemaResult{}, fmt.Errorf("ops:upgrade-php-schema: read migrations table: %w", err)
	}

	hasNative := slices.Contains(seen, nativeSessionsMigration)
	hasLegacy := false
	for _, marker := range legacyPHPMigrationMarkers {
		if slices.Contains(seen, marker) {
			hasLegacy = true
			break
		}
	}

	if hasNative && !hasLegacy {
		return UpgradePHPSchemaResult{AlreadyNative: true}, nil
	}
	if !hasLegacy {
		return UpgradePHPSchemaResult{}, fmt.Errorf("ops:upgrade-php-schema: unrecognized migrations history (neither native Go nor legacy PHP markers found)")
	}

	if err := validateLegacySchemaCompleteness(ctx, seen); err != nil {
		return UpgradePHPSchemaResult{}, err
	}

	if opts.DryRun {
		return inspectLegacySchema(ctx)
	}

	var result UpgradePHPSchemaResult
	execUpgrade := func(txCtx context.Context) error {
		var uErr error
		result, uErr = executeLegacyUpgrade(txCtx)
		return uErr
	}

	if db.From(ctx).Dialect() == db.Postgres {
		if err := db.Transaction(ctx, execUpgrade); err != nil {
			return UpgradePHPSchemaResult{}, err
		}
		return result, nil
	}

	if err := schema.WithoutForeignKeyConstraints(ctx, execUpgrade); err != nil {
		return UpgradePHPSchemaResult{}, err
	}
	return result, nil
}

func inspectLegacySchema(ctx context.Context) (UpgradePHPSchemaResult, error) {
	var res UpgradePHPSchemaResult

	perms, err := readLegacyPermissions(ctx)
	if err != nil {
		return res, err
	}
	res.PermissionsMigrated = len(perms)

	roles, err := readLegacyRoles(ctx)
	if err != nil {
		return res, err
	}
	res.RolesMigrated = len(roles)

	rolePerms, err := readLegacyRolePermissions(ctx)
	if err != nil {
		return res, err
	}
	res.RolePermissionsMigrated = len(rolePerms)

	modelRoles, err := readLegacyModelRoles(ctx, roles)
	if err != nil {
		return res, err
	}
	res.ModelRolesMigrated = len(modelRoles)

	modelPerms, err := readLegacyModelPermissions(ctx, perms)
	if err != nil {
		return res, err
	}
	res.ModelPermissionsMigrated = len(modelPerms)

	mediaRows, err := readLegacyMedia(ctx)
	if err != nil {
		return res, err
	}
	res.MediaMigrated = len(mediaRows)

	convs, msgs, err := readLegacyConversations(ctx)
	if err != nil {
		return res, err
	}
	res.ConversationsMigrated = len(convs)
	res.ConversationMessagesMigrated = len(msgs)

	morphUpdates, err := countLegacyMorphUpdates(ctx)
	if err != nil {
		return res, err
	}
	res.MorphTypesNormalized = morphUpdates

	jsonObjUpdates, err := countLegacyEmptyJSONArrays(ctx)
	if err != nil {
		return res, err
	}
	res.JSONObjectsNormalized = jsonObjUpdates

	twoFactorUpdates, err := readTwoFactorReencryptions(ctx)
	if err != nil {
		return res, err
	}
	res.TwoFactorReencrypted = len(twoFactorUpdates)

	legacyPasskeys, err := readLegacyPasskeyIDs(ctx)
	if err != nil {
		return res, err
	}
	res.LegacyPasskeysRemoved = len(legacyPasskeys)

	res.NativeMigrationsRecorded = len(nativeMigrationNames())
	return res, nil
}

func executeLegacyUpgrade(ctx context.Context) (UpgradePHPSchemaResult, error) {
	var res UpgradePHPSchemaResult

	// 1. Align whatsapp_assistant_sessions.conversation_id uuid -> varchar(36) on PostgreSQL.
	if db.From(ctx).Dialect() == db.Postgres {
		hasWASessions, err := schema.HasTable(ctx, "whatsapp_assistant_sessions")
		if err != nil {
			return res, err
		}
		if hasWASessions {
			hasCol, err := schema.HasColumn(ctx, "whatsapp_assistant_sessions", "conversation_id")
			if err != nil {
				return res, err
			}
			if hasCol {
				if _, err := db.Exec(ctx, "ALTER TABLE whatsapp_assistant_sessions ALTER COLUMN conversation_id TYPE varchar(36) USING conversation_id::text"); err != nil {
					return res, fmt.Errorf("ops:upgrade-php-schema: alter whatsapp_assistant_sessions.conversation_id: %w", err)
				}
			}
		}
	}

	// 2. Read and validate all legacy data BEFORE dropping any tables.
	perms, err := readLegacyPermissions(ctx)
	if err != nil {
		return res, err
	}
	roles, err := readLegacyRoles(ctx)
	if err != nil {
		return res, err
	}
	rolePerms, err := readLegacyRolePermissions(ctx)
	if err != nil {
		return res, err
	}
	modelRoles, err := readLegacyModelRoles(ctx, roles)
	if err != nil {
		return res, err
	}
	modelPerms, err := readLegacyModelPermissions(ctx, perms)
	if err != nil {
		return res, err
	}
	mediaRows, err := readLegacyMedia(ctx)
	if err != nil {
		return res, err
	}
	convs, msgs, err := readLegacyConversations(ctx)
	if err != nil {
		return res, err
	}
	twoFactorUpdates, err := readTwoFactorReencryptions(ctx)
	if err != nil {
		return res, err
	}
	legacyPasskeys, err := readLegacyPasskeyIDs(ctx)
	if err != nil {
		return res, err
	}

	// 3. Normalize morph subject_type values on domain tables.
	morphCount, err := normalizeDomainMorphTypes(ctx)
	if err != nil {
		return res, err
	}
	res.MorphTypesNormalized = morphCount

	// 3b. Normalize PHP empty JSON arrays ("[]") in map-backed JSON columns to "{}".
	jsonObjCount, err := normalizeDomainJSONObjects(ctx)
	if err != nil {
		return res, err
	}
	res.JSONObjectsNormalized = jsonObjCount

	// 4. Unwrap PHP Fortify serialized strings inside encrypted 2FA columns.
	for _, upd := range twoFactorUpdates {
		if _, err := db.Table("users").WhereEq("id", upd.UserID).Update(ctx, upd.Values); err != nil {
			return res, fmt.Errorf("ops:upgrade-php-schema: update 2FA for user %d: %w", upd.UserID, err)
		}
	}
	res.TwoFactorReencrypted = len(twoFactorUpdates)

	// 5. Remove incompatible legacy PHP web-auth/webauthn-lib passkey rows.
	for _, id := range legacyPasskeys {
		if _, err := db.Table("passkeys").WhereEq("id", id).Delete(ctx); err != nil {
			return res, fmt.Errorf("ops:upgrade-php-schema: delete legacy passkey %d: %w", id, err)
		}
	}
	res.LegacyPasskeysRemoved = len(legacyPasskeys)

	// 6. Upgrade Spatie Permission tables to native laravel-permission-go layout.
	if err := rebuildNativePermissionTables(ctx, perms, roles, rolePerms, modelRoles, modelPerms); err != nil {
		return res, err
	}
	if err := teams.EnsureBaseline(ctx); err != nil {
		return res, fmt.Errorf("ops:upgrade-php-schema: ensure baseline roles/permissions: %w", err)
	}
	res.PermissionsMigrated = len(perms)
	res.RolesMigrated = len(roles)
	res.RolePermissionsMigrated = len(rolePerms)
	res.ModelRolesMigrated = len(modelRoles)
	res.ModelPermissionsMigrated = len(modelPerms)

	// 7. Upgrade Spatie Media table to native laravel-medialibrary-go layout.
	if err := rebuildNativeMediaTable(ctx, mediaRows); err != nil {
		return res, err
	}
	res.MediaMigrated = len(mediaRows)

	// 8. Upgrade AI Conversation tables to native go.laravel.com/ai layout.
	if err := rebuildNativeConversationTables(ctx, convs, msgs); err != nil {
		return res, err
	}
	res.ConversationsMigrated = len(convs)
	res.ConversationMessagesMigrated = len(msgs)

	// 9. Recreate transient framework tables in native Laravel Go format.
	for _, tbl := range []string{"sessions", "cache", "cache_locks", "jobs", "failed_jobs", "job_batch_jobs", "job_batches"} {
		if err := schema.DropIfExists(ctx, tbl); err != nil {
			return res, fmt.Errorf("ops:upgrade-php-schema: drop %s: %w", tbl, err)
		}
	}
	if err := session.CreateTable(ctx); err != nil {
		return res, fmt.Errorf("ops:upgrade-php-schema: create native sessions table: %w", err)
	}
	if err := cache.CreateTables(ctx); err != nil {
		return res, fmt.Errorf("ops:upgrade-php-schema: create native cache tables: %w", err)
	}
	if err := queue.CreateTables(ctx); err != nil {
		return res, fmt.Errorf("ops:upgrade-php-schema: create native queue tables: %w", err)
	}

	// 10. Replace legacy migration history with native Laravel Go migration markers.
	names := nativeMigrationNames()
	if _, err := db.Table("migrations").Delete(ctx); err != nil {
		return res, fmt.Errorf("ops:upgrade-php-schema: clear legacy migrations rows: %w", err)
	}
	for _, name := range names {
		if err := db.Table("migrations").Insert(ctx, db.Values{
			"migration": name,
			"batch":     1,
		}); err != nil {
			return res, fmt.Errorf("ops:upgrade-php-schema: record native migration %q: %w", name, err)
		}
	}
	if err := resetPostgresSequence(ctx, "migrations"); err != nil {
		return res, err
	}
	res.NativeMigrationsRecorded = len(names)

	// 11. Re-apply Supabase RLS policies idempotently if present.
	for _, tbl := range rlsTables {
		exists, err := schema.HasTable(ctx, tbl.name)
		if err != nil {
			return res, err
		}
		if exists {
			if err := migrations.ApplyPostgresRLSAndGrants(ctx, tbl.name, tbl.revokePublic); err != nil {
				return res, fmt.Errorf("ops:upgrade-php-schema: apply RLS on %s: %w", tbl.name, err)
			}
		}
	}

	return res, nil
}

type legacyPermissionRow struct {
	ID        int64  `db:"id"`
	Name      string `db:"name"`
	GuardName string `db:"guard_name"`
}

type legacyRoleRow struct {
	ID        int64   `db:"id"`
	Name      string  `db:"name"`
	GuardName string  `db:"guard_name"`
	TeamID    *string `db:"team_id"`
}

type legacyRolePermissionRow struct {
	RoleID       int64 `db:"role_id"`
	PermissionID int64 `db:"permission_id"`
}

type nativeModelRoleRow struct {
	RoleID    int64
	ModelType string
	ModelID   string
	GuardName string
	TeamID    string
}

type nativeModelPermissionRow struct {
	PermissionID int64
	ModelType    string
	ModelID      string
	GuardName    string
	TeamID       string
}

type legacyMediaRow struct {
	ID               int64      `db:"id"`
	ModelType        string     `db:"model_type"`
	ModelID          string     `db:"model_id"`
	UUID             *string    `db:"uuid"`
	CollectionName   string     `db:"collection_name"`
	Name             string     `db:"name"`
	FileName         string     `db:"file_name"`
	MIMEType         *string    `db:"mime_type"`
	Disk             *string    `db:"disk"`
	ConversionsDisk  *string    `db:"conversions_disk"`
	Size             *int64     `db:"size"`
	CustomProperties *string    `db:"custom_properties"`
	OrderColumn      *int64     `db:"order_column"`
	CreatedAt        *time.Time `db:"created_at"`
	UpdatedAt        *time.Time `db:"updated_at"`
}

type nativeConversationRow struct {
	ID        string
	UserID    *string
	Agent     string
	Title     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type nativeConversationMessageRow struct {
	ID             string
	ConversationID string
	UserID         *string
	Agent          string
	Role           string
	Status         string
	Content        string
	Parts          string
	Attachments    *string
	ToolCalls      *string
	ToolResults    *string
	Usage          *string
	Meta           *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type twoFactorUpdate struct {
	UserID int64
	Values db.Values
}

func readLegacyPermissions(ctx context.Context) ([]legacyPermissionRow, error) {
	exists, err := schema.HasTable(ctx, "permissions")
	if err != nil || !exists {
		return nil, err
	}
	return db.Table("permissions").Select("id", "name", "guard_name").OrderBy("id").Get[legacyPermissionRow](ctx)
}

func readLegacyRoles(ctx context.Context) ([]legacyRoleRow, error) {
	exists, err := schema.HasTable(ctx, "roles")
	if err != nil || !exists {
		return nil, err
	}
	hasTeamCol, err := schema.HasColumn(ctx, "roles", "team_id")
	if err != nil {
		return nil, err
	}
	if hasTeamCol {
		return db.Table("roles").SelectRaw("id, name, guard_name, CAST(team_id AS TEXT) AS team_id").OrderBy("id").Get[legacyRoleRow](ctx)
	}
	return db.Table("roles").Select("id", "name", "guard_name").OrderBy("id").Get[legacyRoleRow](ctx)
}

func readLegacyRolePermissions(ctx context.Context) ([]legacyRolePermissionRow, error) {
	exists, err := schema.HasTable(ctx, "role_has_permissions")
	if err != nil || !exists {
		return nil, err
	}
	return db.Table("role_has_permissions").Select("role_id", "permission_id").Get[legacyRolePermissionRow](ctx)
}

func readLegacyModelRoles(ctx context.Context, roles []legacyRoleRow) ([]nativeModelRoleRow, error) {
	exists, err := schema.HasTable(ctx, "model_has_roles")
	if err != nil || !exists {
		return nil, err
	}
	roleGuards := make(map[int64]string, len(roles))
	for _, r := range roles {
		roleGuards[r.ID] = cmp.Or(strings.TrimSpace(r.GuardName), defaultPermissionGuard)
	}

	selectExprs := []string{"role_id", "model_type", "CAST(model_id AS TEXT) AS model_id"}
	hasTeam, err := schema.HasColumn(ctx, "model_has_roles", "team_id")
	if err != nil {
		return nil, err
	}
	if hasTeam {
		selectExprs = append(selectExprs, "CAST(team_id AS TEXT) AS team_id")
	}
	hasGuard, err := schema.HasColumn(ctx, "model_has_roles", "guard_name")
	if err != nil {
		return nil, err
	}
	if hasGuard {
		selectExprs = append(selectExprs, "guard_name")
	}

	type rawRow struct {
		RoleID    int64   `db:"role_id"`
		ModelType string  `db:"model_type"`
		ModelID   string  `db:"model_id"`
		TeamID    *string `db:"team_id"`
		GuardName *string `db:"guard_name"`
	}
	rows, err := db.Table("model_has_roles").SelectRaw(strings.Join(selectExprs, ", ")).Get[rawRow](ctx)
	if err != nil {
		return nil, err
	}

	type dedupKey struct {
		roleID    int64
		modelType string
		modelID   string
		guard     string
		teamID    string
	}
	seen := make(map[dedupKey]bool, len(rows))
	out := make([]nativeModelRoleRow, 0, len(rows))
	for _, r := range rows {
		guard := derefStr(r.GuardName)
		if guard == "" {
			guard = roleGuards[r.RoleID]
		}
		if guard == "" {
			guard = defaultPermissionGuard
		}
		item := nativeModelRoleRow{
			RoleID:    r.RoleID,
			ModelType: normalizeLegacyMorphType(r.ModelType),
			ModelID:   strings.TrimSpace(r.ModelID),
			GuardName: guard,
			TeamID:    strings.TrimSpace(derefStr(r.TeamID)),
		}
		k := dedupKey{item.RoleID, item.ModelType, item.ModelID, item.GuardName, item.TeamID}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, item)
	}
	return out, nil
}

func readLegacyModelPermissions(ctx context.Context, perms []legacyPermissionRow) ([]nativeModelPermissionRow, error) {
	exists, err := schema.HasTable(ctx, "model_has_permissions")
	if err != nil || !exists {
		return nil, err
	}
	permGuards := make(map[int64]string, len(perms))
	for _, p := range perms {
		permGuards[p.ID] = cmp.Or(strings.TrimSpace(p.GuardName), defaultPermissionGuard)
	}

	selectExprs := []string{"permission_id", "model_type", "CAST(model_id AS TEXT) AS model_id"}
	hasTeam, err := schema.HasColumn(ctx, "model_has_permissions", "team_id")
	if err != nil {
		return nil, err
	}
	if hasTeam {
		selectExprs = append(selectExprs, "CAST(team_id AS TEXT) AS team_id")
	}
	hasGuard, err := schema.HasColumn(ctx, "model_has_permissions", "guard_name")
	if err != nil {
		return nil, err
	}
	if hasGuard {
		selectExprs = append(selectExprs, "guard_name")
	}

	type rawRow struct {
		PermissionID int64   `db:"permission_id"`
		ModelType    string  `db:"model_type"`
		ModelID      string  `db:"model_id"`
		TeamID       *string `db:"team_id"`
		GuardName    *string `db:"guard_name"`
	}
	rows, err := db.Table("model_has_permissions").SelectRaw(strings.Join(selectExprs, ", ")).Get[rawRow](ctx)
	if err != nil {
		return nil, err
	}

	type dedupKey struct {
		permID    int64
		modelType string
		modelID   string
		guard     string
		teamID    string
	}
	seen := make(map[dedupKey]bool, len(rows))
	out := make([]nativeModelPermissionRow, 0, len(rows))
	for _, r := range rows {
		guard := derefStr(r.GuardName)
		if guard == "" {
			guard = permGuards[r.PermissionID]
		}
		if guard == "" {
			guard = defaultPermissionGuard
		}
		item := nativeModelPermissionRow{
			PermissionID: r.PermissionID,
			ModelType:    normalizeLegacyMorphType(r.ModelType),
			ModelID:      strings.TrimSpace(r.ModelID),
			GuardName:    guard,
			TeamID:       strings.TrimSpace(derefStr(r.TeamID)),
		}
		k := dedupKey{item.PermissionID, item.ModelType, item.ModelID, item.GuardName, item.TeamID}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, item)
	}
	return out, nil
}

func rebuildNativePermissionTables(
	ctx context.Context,
	perms []legacyPermissionRow,
	roles []legacyRoleRow,
	rolePerms []legacyRolePermissionRow,
	modelRoles []nativeModelRoleRow,
	modelPerms []nativeModelPermissionRow,
) error {
	for _, tbl := range []string{"model_has_permissions", "model_has_roles", "role_has_permissions", "roles", "permissions"} {
		if err := schema.DropIfExists(ctx, tbl); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: drop %s: %w", tbl, err)
		}
	}

	// Schema matches github.com/spatie/laravel-permission-go@v0.1.5 native createTables verbatim.
	if err := schema.Create(ctx, "permissions", func(b *schema.Blueprint) {
		b.BigIncrements("id")
		b.String("name").Length(191)
		b.String("guard_name").Length(64)
		b.Unique("name", "guard_name")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "roles", func(b *schema.Blueprint) {
		b.BigIncrements("id")
		b.String("name").Length(191)
		b.String("guard_name").Length(64)
		b.String("team_id").Length(64).Default("")
		b.Unique("name", "guard_name", "team_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "role_has_permissions", func(b *schema.Blueprint) {
		b.ForeignID("role_id").References("roles", "id").CascadeOnDelete()
		b.ForeignID("permission_id").References("permissions", "id").CascadeOnDelete()
		b.Primary("role_id", "permission_id")
	}); err != nil {
		return err
	}
	for _, pivot := range []struct{ table, key, target string }{
		{"model_has_roles", "role_id", "roles"},
		{"model_has_permissions", "permission_id", "permissions"},
	} {
		if err := schema.Create(ctx, pivot.table, func(b *schema.Blueprint) {
			b.ForeignID(pivot.key).References(pivot.target, "id").CascadeOnDelete()
			b.String("model_type").Length(100)
			b.String("model_id").Length(191)
			b.String("guard_name").Length(64)
			b.String("team_id").Length(64).Default("")
			b.Primary(pivot.key, "model_type", "model_id", "guard_name", "team_id")
			b.Index("model_type", "model_id", "guard_name", "team_id")
		}); err != nil {
			return err
		}
	}

	for _, p := range perms {
		if err := db.Table("permissions").Insert(ctx, db.Values{
			"id":         p.ID,
			"name":       p.Name,
			"guard_name": cmp.Or(strings.TrimSpace(p.GuardName), defaultPermissionGuard),
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert permission %d: %w", p.ID, err)
		}
	}
	for _, r := range roles {
		if err := db.Table("roles").Insert(ctx, db.Values{
			"id":         r.ID,
			"name":       r.Name,
			"guard_name": cmp.Or(strings.TrimSpace(r.GuardName), defaultPermissionGuard),
			"team_id":    strings.TrimSpace(derefStr(r.TeamID)),
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert role %d: %w", r.ID, err)
		}
	}
	type rpKey struct{ roleID, permID int64 }
	seenRP := make(map[rpKey]bool, len(rolePerms))
	for _, rp := range rolePerms {
		k := rpKey{rp.RoleID, rp.PermissionID}
		if seenRP[k] {
			continue
		}
		seenRP[k] = true
		if err := db.Table("role_has_permissions").Insert(ctx, db.Values{
			"role_id":       rp.RoleID,
			"permission_id": rp.PermissionID,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert role_has_permissions (%d,%d): %w", rp.RoleID, rp.PermissionID, err)
		}
	}
	for _, mr := range modelRoles {
		if err := db.Table("model_has_roles").Insert(ctx, db.Values{
			"role_id":    mr.RoleID,
			"model_type": mr.ModelType,
			"model_id":   mr.ModelID,
			"guard_name": mr.GuardName,
			"team_id":    mr.TeamID,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert model_has_roles: %w", err)
		}
	}
	for _, mp := range modelPerms {
		if err := db.Table("model_has_permissions").Insert(ctx, db.Values{
			"permission_id": mp.PermissionID,
			"model_type":    mp.ModelType,
			"model_id":      mp.ModelID,
			"guard_name":    mp.GuardName,
			"team_id":       mp.TeamID,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert model_has_permissions: %w", err)
		}
	}

	if err := resetPostgresSequence(ctx, "permissions"); err != nil {
		return err
	}
	return resetPostgresSequence(ctx, "roles")
}

func readLegacyMedia(ctx context.Context) ([]legacyMediaRow, error) {
	exists, err := schema.HasTable(ctx, "media")
	if err != nil || !exists {
		return nil, err
	}
	hasModelType, err := schema.HasColumn(ctx, "media", "model_type")
	if err != nil {
		return nil, err
	}
	if !hasModelType {
		return nil, fmt.Errorf("ops:upgrade-php-schema: media table does not have legacy model_type column")
	}
	return db.Table("media").
		SelectRaw(
			"id, model_type, CAST(model_id AS TEXT) AS model_id, CAST(uuid AS TEXT) AS uuid, " +
				"collection_name, name, file_name, mime_type, disk, conversions_disk, size, " +
				"CAST(custom_properties AS TEXT) AS custom_properties, order_column, created_at, updated_at",
		).
		OrderBy("id").
		Get[legacyMediaRow](ctx)
}

func rebuildNativeMediaTable(ctx context.Context, rows []legacyMediaRow) error {
	if err := schema.DropIfExists(ctx, "media"); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: drop media: %w", err)
	}
	if err := medialibrary.CreateMediaTable(ctx); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: create native media table: %w", err)
	}

	now := time.Now().UTC()
	for _, r := range rows {
		createdAt := now
		if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
			createdAt = r.CreatedAt.UTC()
		}
		updatedAt := createdAt
		if r.UpdatedAt != nil && !r.UpdatedAt.IsZero() {
			updatedAt = r.UpdatedAt.UTC()
		}
		var size int64
		if r.Size != nil {
			size = *r.Size
		}
		var orderCol int64
		if r.OrderColumn != nil {
			orderCol = *r.OrderColumn
		}

		customProps := normalizeJSONObject(derefStr(r.CustomProperties))
		if err := db.Table("media").Insert(ctx, db.Values{
			"id":                    r.ID,
			"owner_type":            normalizeLegacyMorphType(r.ModelType),
			"owner_id":              strings.TrimSpace(r.ModelID),
			"collection_name":       r.CollectionName,
			"order_column":          orderCol,
			"revision":              1,
			"uuid":                  derefStr(r.UUID),
			"connection":            "",
			"name":                  r.Name,
			"file_name":             r.FileName,
			"mime_type":             derefStr(r.MIMEType),
			"disk":                  cmp.Or(derefStr(r.Disk), defaultMediaDisk),
			"conversions_disk":      derefStr(r.ConversionsDisk),
			"original_path":         fmt.Sprintf("%d/%s", r.ID, r.FileName),
			"size":                  size,
			"custom_properties":     customProps,
			"manipulations":         "{}",
			"generated_conversions": "{}",
			"responsive_images":     "{}",
			"placeholders":          "{}",
			"created_at":            createdAt,
			"updated_at":            updatedAt,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert media %d: %w", r.ID, err)
		}
	}

	return resetPostgresSequence(ctx, "media")
}

func readLegacyConversations(ctx context.Context) ([]nativeConversationRow, []nativeConversationMessageRow, error) {
	hasConvs, err := schema.HasTable(ctx, "agent_conversations")
	if err != nil {
		return nil, nil, err
	}
	hasMsgs, err := schema.HasTable(ctx, "agent_conversation_messages")
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()
	var msgs []nativeConversationMessageRow
	convAgents := make(map[string]string)

	if hasMsgs {
		selectExprs := []string{
			"id", "conversation_id", "agent", "role", "content",
			"CAST(attachments AS TEXT) AS attachments",
			"CAST(tool_calls AS TEXT) AS tool_calls",
			"CAST(tool_results AS TEXT) AS tool_results",
			"CAST(usage AS TEXT) AS usage",
			"CAST(meta AS TEXT) AS meta",
		}
		hasCreatedAt := false
		for _, opt := range []string{"participant_type", "participant_id", "user_id", "status", "steps", "approval_state", "created_at", "updated_at"} {
			hasCol, colErr := schema.HasColumn(ctx, "agent_conversation_messages", opt)
			if colErr != nil {
				return nil, nil, colErr
			}
			if !hasCol {
				continue
			}
			switch opt {
			case "participant_id", "user_id", "steps", "approval_state":
				selectExprs = append(selectExprs, "CAST("+opt+" AS TEXT) AS "+opt)
			case "created_at":
				hasCreatedAt = true
				selectExprs = append(selectExprs, opt)
			default:
				selectExprs = append(selectExprs, opt)
			}
		}

		type rawMsg struct {
			ID              string     `db:"id"`
			ConversationID  string     `db:"conversation_id"`
			ParticipantType *string    `db:"participant_type"`
			ParticipantID   *string    `db:"participant_id"`
			UserID          *string    `db:"user_id"`
			Agent           *string    `db:"agent"`
			Role            string     `db:"role"`
			Status          *string    `db:"status"`
			Content         *string    `db:"content"`
			Attachments     *string    `db:"attachments"`
			ToolCalls       *string    `db:"tool_calls"`
			ToolResults     *string    `db:"tool_results"`
			Steps           *string    `db:"steps"`
			ApprovalState   *string    `db:"approval_state"`
			Usage           *string    `db:"usage"`
			Meta            *string    `db:"meta"`
			CreatedAt       *time.Time `db:"created_at"`
			UpdatedAt       *time.Time `db:"updated_at"`
		}

		q := db.Table("agent_conversation_messages").SelectRaw(strings.Join(selectExprs, ", "))
		if hasCreatedAt {
			q = q.OrderBy("created_at")
		}
		rawRows, err := q.OrderBy("id").Get[rawMsg](ctx)
		if err != nil {
			return nil, nil, err
		}

		pendingConvSet := map[string]struct{}{}
		msgs = make([]nativeConversationMessageRow, 0, len(rawRows))
		for _, r := range rawRows {
			st := strings.ToLower(strings.TrimSpace(derefStr(r.Status)))
			isPendingStatus := st != "" && st != string(ai.MessageStatusCompleted) && st != string(ai.MessageStatusFailed)
			hasApprovalState, stateErr := hasPendingLegacyApprovalState(r.ApprovalState)
			if stateErr != nil {
				return nil, nil, fmt.Errorf("ops:upgrade-php-schema: message %s (conversation %s) has malformed approval_state: %w", r.ID, r.ConversationID, stateErr)
			}
			if isPendingStatus || hasApprovalState {
				pendingConvSet[r.ConversationID] = struct{}{}
			}
		}
		if len(pendingConvSet) > 0 {
			pendingConvIDs := make([]string, 0, len(pendingConvSet))
			for convID := range pendingConvSet {
				pendingConvIDs = append(pendingConvIDs, convID)
			}
			slices.Sort(pendingConvIDs)
			return nil, nil, fmt.Errorf(
				"ops:upgrade-php-schema: found %d conversation(s) with pending AI tool approvals or incomplete turns (%s); approve or decline all pending assistant actions before running cutover",
				len(pendingConvIDs),
				strings.Join(pendingConvIDs, ", "),
			)
		}

		for _, r := range rawRows {
			content := derefStr(r.Content)
			partsJSON, callsOut, resultsOut, err := translateLegacyMessageToolHistory(content, r.ToolCalls, r.ToolResults, r.Steps)
			if err != nil {
				return nil, nil, fmt.Errorf("ops:upgrade-php-schema: translate message %s tool history: %w", r.ID, err)
			}
			attachmentsOut, err := translateLegacyAttachments(r.Attachments)
			if err != nil {
				return nil, nil, fmt.Errorf("ops:upgrade-php-schema: translate message %s attachments: %w", r.ID, err)
			}
			agentName := normalizeLegacyAgentName(derefStr(r.Agent))
			if convAgents[r.ConversationID] == "" {
				convAgents[r.ConversationID] = agentName
			}
			createdAt := now
			if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
				createdAt = r.CreatedAt.UTC()
			}
			updatedAt := createdAt
			if r.UpdatedAt != nil && !r.UpdatedAt.IsZero() {
				updatedAt = r.UpdatedAt.UTC()
			}
			msgs = append(msgs, nativeConversationMessageRow{
				ID:             r.ID,
				ConversationID: r.ConversationID,
				UserID:         mapLegacyConversationOwner(r.ParticipantType, r.ParticipantID, r.UserID),
				Agent:          agentName,
				Role:           r.Role,
				Status:         cmp.Or(strings.TrimSpace(derefStr(r.Status)), string(ai.MessageStatusCompleted)),
				Content:        content,
				Parts:          partsJSON,
				Attachments:    attachmentsOut,
				ToolCalls:      callsOut,
				ToolResults:    resultsOut,
				Usage:          r.Usage,
				Meta:           r.Meta,
				CreatedAt:      createdAt,
				UpdatedAt:      updatedAt,
			})
		}
	}

	var convs []nativeConversationRow
	if hasConvs {
		selectExprs := []string{"id", "title"}
		for _, opt := range []string{"participant_type", "participant_id", "user_id", "agent", "created_at", "updated_at"} {
			hasCol, colErr := schema.HasColumn(ctx, "agent_conversations", opt)
			if colErr != nil {
				return nil, nil, colErr
			}
			if !hasCol {
				continue
			}
			switch opt {
			case "participant_id", "user_id":
				selectExprs = append(selectExprs, "CAST("+opt+" AS TEXT) AS "+opt)
			default:
				selectExprs = append(selectExprs, opt)
			}
		}

		type rawConv struct {
			ID              string     `db:"id"`
			ParticipantType *string    `db:"participant_type"`
			ParticipantID   *string    `db:"participant_id"`
			UserID          *string    `db:"user_id"`
			Agent           *string    `db:"agent"`
			Title           *string    `db:"title"`
			CreatedAt       *time.Time `db:"created_at"`
			UpdatedAt       *time.Time `db:"updated_at"`
		}

		rawRows, err := db.Table("agent_conversations").SelectRaw(strings.Join(selectExprs, ", ")).OrderBy("id").Get[rawConv](ctx)
		if err != nil {
			return nil, nil, err
		}

		convs = make([]nativeConversationRow, 0, len(rawRows))
		for _, r := range rawRows {
			agentName := derefStr(r.Agent)
			if agentName == "" {
				agentName = convAgents[r.ID]
			}
			agentName = normalizeLegacyAgentName(agentName)
			createdAt := now
			if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
				createdAt = r.CreatedAt.UTC()
			}
			updatedAt := createdAt
			if r.UpdatedAt != nil && !r.UpdatedAt.IsZero() {
				updatedAt = r.UpdatedAt.UTC()
			}
			convs = append(convs, nativeConversationRow{
				ID:        r.ID,
				UserID:    mapLegacyConversationOwner(r.ParticipantType, r.ParticipantID, r.UserID),
				Agent:     agentName,
				Title:     cmp.Or(derefStr(r.Title), "New conversation"),
				CreatedAt: createdAt,
				UpdatedAt: updatedAt,
			})
		}
	}

	return convs, msgs, nil
}

func rebuildNativeConversationTables(ctx context.Context, convs []nativeConversationRow, msgs []nativeConversationMessageRow) error {
	if err := schema.DropIfExists(ctx, "agent_conversation_messages"); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: drop agent_conversation_messages: %w", err)
	}
	if err := schema.DropIfExists(ctx, "agent_conversations"); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: drop agent_conversations: %w", err)
	}
	if err := ai.CreateTables(ctx); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: create native ai tables: %w", err)
	}

	for _, c := range convs {
		var userID any
		if c.UserID != nil && *c.UserID != "" {
			userID = *c.UserID
		}
		if err := db.Table("agent_conversations").Insert(ctx, db.Values{
			"id":            c.ID,
			"user_id":       userID,
			"agent":         c.Agent,
			"title":         c.Title,
			"pending_state": nil,
			"created_at":    c.CreatedAt,
			"updated_at":    c.UpdatedAt,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert conversation %s: %w", c.ID, err)
		}
	}

	for _, m := range msgs {
		var userID any
		if m.UserID != nil && *m.UserID != "" {
			userID = *m.UserID
		}
		if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
			"id":              m.ID,
			"conversation_id": m.ConversationID,
			"user_id":         userID,
			"agent":           m.Agent,
			"role":            m.Role,
			"status":          m.Status,
			"content":         m.Content,
			"parts":           m.Parts,
			"attachments":     nullableStr(m.Attachments),
			"tool_calls":      nullableStr(m.ToolCalls),
			"tool_results":    nullableStr(m.ToolResults),
			"usage":           nullableStr(m.Usage),
			"meta":            nullableStr(m.Meta),
			"created_at":      m.CreatedAt,
			"updated_at":      m.UpdatedAt,
		}); err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: insert conversation message %s: %w", m.ID, err)
		}
	}

	return nil
}

func countLegacyMorphUpdates(ctx context.Context) (int, error) {
	total := 0
	for _, tbl := range morphSubjectTables {
		exists, err := schema.HasTable(ctx, tbl)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}
		type row struct {
			ID          int64   `db:"id"`
			SubjectType *string `db:"subject_type"`
		}
		rows, err := db.Table(tbl).Select("id", "subject_type").WhereNotNull("subject_type").Get[row](ctx)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			orig := derefStr(r.SubjectType)
			if isLegacyPHPMorphType(orig) && normalizeLegacyMorphType(orig) != orig {
				total++
			}
		}
	}
	return total, nil
}

func normalizeDomainMorphTypes(ctx context.Context) (int, error) {
	total := 0
	for _, tbl := range morphSubjectTables {
		exists, err := schema.HasTable(ctx, tbl)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}
		type row struct {
			ID          int64   `db:"id"`
			SubjectType *string `db:"subject_type"`
		}
		rows, err := db.Table(tbl).Select("id", "subject_type").WhereNotNull("subject_type").Get[row](ctx)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			orig := derefStr(r.SubjectType)
			if !isLegacyPHPMorphType(orig) {
				continue
			}
			next := normalizeLegacyMorphType(orig)
			if next == orig {
				continue
			}
			if _, err := db.Table(tbl).WhereEq("id", r.ID).Update(ctx, db.Values{"subject_type": next}); err != nil {
				return 0, fmt.Errorf("ops:upgrade-php-schema: normalize %s.%d subject_type: %w", tbl, r.ID, err)
			}
			total++
		}
	}
	return total, nil
}

func isEmptyJSONArray(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "[") {
		return false
	}
	var arr []any
	return json.Unmarshal([]byte(trimmed), &arr) == nil && arr != nil && len(arr) == 0
}

func countLegacyEmptyJSONArrays(ctx context.Context) (int, error) {
	total := 0
	for _, entry := range domainJSONObjectColumns {
		exists, err := schema.HasTable(ctx, entry.table)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}
		hasCol, err := schema.HasColumn(ctx, entry.table, entry.column)
		if err != nil {
			return 0, err
		}
		if !hasCol {
			continue
		}
		type row struct {
			ID     int64   `db:"id"`
			RawVal *string `db:"raw_val"`
		}
		rows, err := db.Table(entry.table).
			SelectRaw(fmt.Sprintf("id, CAST(%s AS TEXT) AS raw_val", entry.column)).
			WhereNotNull(entry.column).
			Get[row](ctx)
		if err != nil {
			return 0, fmt.Errorf("ops:upgrade-php-schema: inspect %s.%s: %w", entry.table, entry.column, err)
		}
		for _, r := range rows {
			if isEmptyJSONArray(derefStr(r.RawVal)) {
				total++
			}
		}
	}
	return total, nil
}

func normalizeDomainJSONObjects(ctx context.Context) (int, error) {
	total := 0
	for _, entry := range domainJSONObjectColumns {
		exists, err := schema.HasTable(ctx, entry.table)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}
		hasCol, err := schema.HasColumn(ctx, entry.table, entry.column)
		if err != nil {
			return 0, err
		}
		if !hasCol {
			continue
		}
		type row struct {
			ID     int64   `db:"id"`
			RawVal *string `db:"raw_val"`
		}
		rows, err := db.Table(entry.table).
			SelectRaw(fmt.Sprintf("id, CAST(%s AS TEXT) AS raw_val", entry.column)).
			WhereNotNull(entry.column).
			Get[row](ctx)
		if err != nil {
			return 0, fmt.Errorf("ops:upgrade-php-schema: read %s.%s: %w", entry.table, entry.column, err)
		}
		for _, r := range rows {
			if !isEmptyJSONArray(derefStr(r.RawVal)) {
				continue
			}
			if _, err := db.Table(entry.table).WhereEq("id", r.ID).Update(ctx, db.Values{entry.column: "{}"}); err != nil {
				return 0, fmt.Errorf("ops:upgrade-php-schema: normalize %s.%d %s: %w", entry.table, r.ID, entry.column, err)
			}
			total++
		}
	}
	return total, nil
}

func readTwoFactorReencryptions(ctx context.Context) ([]twoFactorUpdate, error) {
	exists, err := schema.HasTable(ctx, "users")
	if err != nil || !exists {
		return nil, err
	}
	hasSecret, err := schema.HasColumn(ctx, "users", "two_factor_secret")
	if err != nil || !hasSecret {
		return nil, err
	}
	hasRecovery, err := schema.HasColumn(ctx, "users", "two_factor_recovery_codes")
	if err != nil {
		return nil, err
	}

	cols := []string{"id", "two_factor_secret"}
	if hasRecovery {
		cols = append(cols, "two_factor_recovery_codes")
	}

	type row struct {
		ID                     int64   `db:"id"`
		TwoFactorSecret        *string `db:"two_factor_secret"`
		TwoFactorRecoveryCodes *string `db:"two_factor_recovery_codes"`
	}
	rows, err := db.Table("users").Select(cols...).Get[row](ctx)
	if err != nil {
		return nil, err
	}

	var updates []twoFactorUpdate
	for _, r := range rows {
		vals := db.Values{}

		if secret := derefStr(r.TwoFactorSecret); secret != "" {
			plain, err := crypt.DecryptString(ctx, secret)
			if err != nil {
				return nil, fmt.Errorf("ops:upgrade-php-schema: decrypt two_factor_secret for user %d: %w", r.ID, err)
			}
			if inner, wrapped := unwrapPHPSerializedString(plain); wrapped {
				reenc, err := crypt.EncryptString(ctx, inner)
				if err != nil {
					return nil, fmt.Errorf("ops:upgrade-php-schema: re-encrypt two_factor_secret for user %d: %w", r.ID, err)
				}
				vals["two_factor_secret"] = reenc
			}
		}

		if recovery := derefStr(r.TwoFactorRecoveryCodes); recovery != "" {
			plain, err := crypt.DecryptString(ctx, recovery)
			if err != nil {
				return nil, fmt.Errorf("ops:upgrade-php-schema: decrypt two_factor_recovery_codes for user %d: %w", r.ID, err)
			}
			if inner, wrapped := unwrapPHPSerializedString(plain); wrapped {
				reenc, err := crypt.EncryptString(ctx, inner)
				if err != nil {
					return nil, fmt.Errorf("ops:upgrade-php-schema: re-encrypt two_factor_recovery_codes for user %d: %w", r.ID, err)
				}
				vals["two_factor_recovery_codes"] = reenc
			}
		}

		if len(vals) > 0 {
			updates = append(updates, twoFactorUpdate{UserID: r.ID, Values: vals})
		}
	}
	return updates, nil
}

func readLegacyPasskeyIDs(ctx context.Context) ([]int64, error) {
	exists, err := schema.HasTable(ctx, "passkeys")
	if err != nil || !exists {
		return nil, err
	}
	type row struct {
		ID         int64   `db:"id"`
		Credential *string `db:"credential"`
	}
	rows, err := db.Table("passkeys").SelectRaw("id, CAST(credential AS TEXT) AS credential").Get[row](ctx)
	if err != nil {
		return nil, err
	}

	var ids []int64
	for _, r := range rows {
		raw := strings.TrimSpace(derefStr(r.Credential))
		if raw == "" {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			continue
		}
		_, hasLegacyID := payload["publicKeyCredentialId"]
		_, hasGoID := payload["ID"]
		_, hasGoPubKey := payload["PublicKey"]
		if hasLegacyID && !hasGoID && !hasGoPubKey {
			ids = append(ids, r.ID)
		}
	}
	return ids, nil
}

func isLegacyPHPMorphType(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return strings.HasPrefix(trimmed, `App\Models\`) || strings.HasPrefix(trimmed, `\App\Models\`)
}

func normalizeLegacyMorphType(raw string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), `\`)
	if trimmed == "" {
		return ""
	}
	if trimmed == `App\Models\Membership` || trimmed == `App\Models\TeamMember` {
		return "membership"
	}
	if className, ok := strings.CutPrefix(trimmed, `App\Models\`); ok && className != "" {
		if idx := strings.LastIndex(className, `\`); idx >= 0 {
			className = className[idx+1:]
		}
		return db.ColumnName(className)
	}
	return trimmed
}

func normalizeLegacyAgentName(raw string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), `\`)
	if trimmed == "" || trimmed == legacyAssistantAgentClass {
		return defaultAssistantAgent
	}
	return trimmed
}

func mapLegacyConversationOwner(participantType, participantID, legacyUserID *string) *string {
	pType := strings.TrimPrefix(strings.TrimSpace(derefStr(participantType)), `\`)
	pID := strings.TrimSpace(derefStr(participantID))
	if pID != "" {
		if pType == `App\Models\Membership` || strings.HasSuffix(pType, `TeamMember`) || pType == "membership" {
			val := "membership:" + pID
			return &val
		}
		return &pID
	}
	if uID := strings.TrimSpace(derefStr(legacyUserID)); uID != "" {
		return &uID
	}
	return nil
}

func unwrapPHPSerializedString(raw string) (string, bool) {
	if !strings.HasPrefix(raw, "s:") || !strings.HasSuffix(raw, `";`) {
		return raw, false
	}
	rest := raw[2:]
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 {
		return raw, false
	}
	length, err := strconv.Atoi(rest[:colon])
	if err != nil || length < 0 {
		return raw, false
	}
	quoted := rest[colon+1:]
	if len(quoted) != length+3 || quoted[0] != '"' || quoted[len(quoted)-2] != '"' || quoted[len(quoted)-1] != ';' {
		return raw, false
	}
	return quoted[1 : 1+length], true
}

func normalizeJSONObject(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" || trimmed == "[]" {
		return "{}"
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
		b, mErr := json.Marshal(obj)
		if mErr == nil {
			return string(b)
		}
	}
	return "{}"
}

func nativeMigrationNames() []string {
	set := make(map[string]struct{}, len(migrations.All)+3)
	for _, m := range migrations.All {
		set[m.Name] = struct{}{}
	}
	set[nativePermissionMigration] = struct{}{}
	set[nativeMediaCreateMigration] = struct{}{}
	set[nativeMediaUpgradeMigration] = struct{}{}

	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func resetPostgresSequence(ctx context.Context, table string) error {
	if db.From(ctx).Dialect() != db.Postgres {
		return nil
	}
	query := fmt.Sprintf(
		"SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE((SELECT MAX(id) FROM %s), 1), (SELECT COUNT(*) > 0 FROM %s))",
		table, table, table,
	)
	if _, err := db.Exec(ctx, query); err != nil {
		return fmt.Errorf("ops:upgrade-php-schema: reset sequence for %s: %w", table, err)
	}
	return nil
}

func derefStr(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}

func nullableStr(ptr *string) any {
	if ptr == nil {
		return nil
	}
	return *ptr
}

type legacyConversationStep struct {
	Content     string           `json:"content"`
	Text        string           `json:"text"`
	Reasoning   string           `json:"reasoning"`
	ToolCalls   []map[string]any `json:"tool_calls"`
	ToolResults []map[string]any `json:"tool_results"`
}

func translateLegacyMessageToolHistory(content string, toolCallsRaw, toolResultsRaw, stepsRaw *string) (string, *string, *string, error) {
	var callsOut, resultsOut *string

	existingCalls, err := decodeLegacyToolCalls(toolCallsRaw)
	if err != nil {
		return "", nil, nil, err
	}
	existingResults, err := decodeLegacyToolResults(toolResultsRaw)
	if err != nil {
		return "", nil, nil, err
	}

	var stepCalls []ai.ToolCall
	var stepResults []ai.ToolResult
	var reasonings []string
	var stepTexts []string

	rawSteps := strings.TrimSpace(derefStr(stepsRaw))
	if rawSteps != "" && rawSteps != "null" && rawSteps != "[]" {
		var steps []legacyConversationStep
		if err := json.Unmarshal([]byte(rawSteps), &steps); err != nil {
			return "", nil, nil, fmt.Errorf("decode steps: %w", err)
		}
		for _, step := range steps {
			if r := strings.TrimSpace(step.Reasoning); r != "" {
				reasonings = append(reasonings, r)
			}
			stepText := step.Content
			if stepText == "" {
				stepText = step.Text
			}
			if stepText != "" {
				stepTexts = append(stepTexts, stepText)
			}
			for _, rawCall := range step.ToolCalls {
				call, res, hasRes, convErr := convertLegacyToolCallEntry(rawCall)
				if convErr != nil {
					return "", nil, nil, convErr
				}
				stepCalls = append(stepCalls, call)
				if hasRes {
					stepResults = append(stepResults, res)
				}
			}
			for _, rawRes := range step.ToolResults {
				res, convErr := convertLegacyToolResultEntry(rawRes)
				if convErr != nil {
					return "", nil, nil, convErr
				}
				stepResults = append(stepResults, res)
			}
		}
	}

	// Prefer existing non-empty tool_calls/tool_results if present; otherwise populate from steps.
	finalCalls := existingCalls
	if len(finalCalls) == 0 && len(stepCalls) > 0 {
		finalCalls = stepCalls
	}
	finalResults := existingResults
	if len(finalResults) == 0 && len(stepResults) > 0 {
		finalResults = stepResults
	}

	// Keep parts replay-safe: go.laravel.com/ai replays parts directly to
	// Gemini/OpenAI/Anthropic, which reject unpaired PartToolCall or
	// PartToolResult on RoleAssistant. UI history reads tool_calls/tool_results
	// columns from the assistant row directly.
	var parts []ai.ContentPart
	for _, r := range reasonings {
		parts = append(parts, ai.ReasoningPart(r))
	}
	text := content
	if text == "" && len(stepTexts) > 0 {
		text = strings.Join(stepTexts, "\n")
	}
	if text != "" || len(parts) == 0 {
		parts = append(parts, ai.TextPart(text))
	}

	if len(finalCalls) > 0 {
		b, err := json.Marshal(finalCalls)
		if err != nil {
			return "", nil, nil, err
		}
		s := string(b)
		callsOut = &s
	}
	if len(finalResults) > 0 {
		b, err := json.Marshal(finalResults)
		if err != nil {
			return "", nil, nil, err
		}
		s := string(b)
		resultsOut = &s
	}

	partsBytes, err := json.Marshal(parts)
	if err != nil {
		return "", nil, nil, err
	}
	return string(partsBytes), callsOut, resultsOut, nil
}

func decodeLegacyToolCalls(rawPtr *string) ([]ai.ToolCall, error) {
	raw := strings.TrimSpace(derefStr(rawPtr))
	if raw == "" || raw == "null" || raw == "[]" {
		return nil, nil
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("decode tool_calls: %w", err)
	}
	out := make([]ai.ToolCall, 0, len(entries))
	for _, entry := range entries {
		call, _, _, err := convertLegacyToolCallEntry(entry)
		if err != nil {
			return nil, err
		}
		out = append(out, call)
	}
	return out, nil
}

func decodeLegacyToolResults(rawPtr *string) ([]ai.ToolResult, error) {
	raw := strings.TrimSpace(derefStr(rawPtr))
	if raw == "" || raw == "null" || raw == "[]" {
		return nil, nil
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("decode tool_results: %w", err)
	}
	out := make([]ai.ToolResult, 0, len(entries))
	for _, entry := range entries {
		res, err := convertLegacyToolResultEntry(entry)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, nil
}

func convertLegacyToolResultEntry(entry map[string]any) (ai.ToolResult, error) {
	callID, _ := entry["call_id"].(string)
	if callID == "" {
		callID, _ = entry["id"].(string)
	}
	name, _ := entry["name"].(string)
	denied, _ := entry["denied"].(bool)
	failed, _ := entry["failed"].(bool)
	isErr, _ := entry["is_error"].(bool)

	var rawOutput any
	if v, ok := entry["output"]; ok {
		rawOutput = v
	} else {
		rawOutput = entry["result"]
	}
	output, err := normalizeToolResultOutput(rawOutput, denied, failed)
	if err != nil {
		return ai.ToolResult{}, err
	}
	return ai.ToolResult{
		CallID:  callID,
		Name:    name,
		Output:  output,
		IsError: isErr || denied || failed,
	}, nil
}

func convertLegacyToolCallEntry(entry map[string]any) (ai.ToolCall, ai.ToolResult, bool, error) {
	id, _ := entry["id"].(string)
	name, _ := entry["name"].(string)

	argsBytes := []byte("{}")
	if rawArgs, ok := entry["arguments"]; ok && rawArgs != nil {
		if strArgs, isStr := rawArgs.(string); isStr {
			trimmed := strings.TrimSpace(strArgs)
			if trimmed != "" && json.Valid([]byte(trimmed)) {
				argsBytes = []byte(trimmed)
			}
		} else {
			b, err := json.Marshal(rawArgs)
			if err != nil {
				return ai.ToolCall{}, ai.ToolResult{}, false, fmt.Errorf("marshal tool arguments for %s: %w", name, err)
			}
			argsBytes = b
		}
	}

	call := ai.ToolCall{
		ID:        id,
		Name:      name,
		Arguments: jsontext.Value(argsBytes),
	}

	rawRes, hasRes := entry["result"]
	if !hasRes {
		return call, ai.ToolResult{}, false, nil
	}
	denied, _ := entry["denied"].(bool)
	failed, _ := entry["failed"].(bool)
	output, err := normalizeToolResultOutput(rawRes, denied, failed)
	if err != nil {
		return ai.ToolCall{}, ai.ToolResult{}, false, fmt.Errorf("marshal tool result for %s: %w", name, err)
	}
	return call, ai.ToolResult{
		CallID:  id,
		Name:    name,
		Output:  output,
		IsError: denied || failed,
	}, true, nil
}

func normalizeToolResultOutput(raw any, denied, failed bool) (jsontext.Value, error) {
	var payload []byte
	switch v := raw.(type) {
	case nil:
		payload = []byte("null")
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed != "" && json.Valid([]byte(trimmed)) {
			payload = []byte(trimmed)
		} else {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			payload = b
		}
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		payload = b
	}

	if denied || failed {
		var obj map[string]any
		if json.Unmarshal(payload, &obj) == nil && obj != nil {
			if denied {
				obj["denied"] = true
			}
			if failed {
				if _, exists := obj["error"]; !exists {
					obj["error"] = "Tool execution failed."
				}
			}
			b, err := json.Marshal(obj)
			if err != nil {
				return nil, err
			}
			payload = b
		} else {
			var wrapped any
			_ = json.Unmarshal(payload, &wrapped)
			obj = map[string]any{}
			if wrapped != nil {
				obj["result"] = wrapped
			}
			if denied {
				obj["denied"] = true
			}
			if failed {
				if s, ok := wrapped.(string); ok && strings.TrimSpace(s) != "" {
					obj["error"] = s
				} else {
					obj["error"] = "Tool execution failed."
				}
			}
			b, err := json.Marshal(obj)
			if err != nil {
				return nil, err
			}
			payload = b
		}
	}

	return jsontext.Value(payload), nil
}

func translateLegacyAttachments(rawPtr *string) (*string, error) {
	raw := strings.TrimSpace(derefStr(rawPtr))
	if raw == "" || raw == "null" || raw == "[]" {
		return nil, nil
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("decode attachments: %w", err)
	}
	out := make([]ai.Attachment, 0, len(entries))
	for _, entry := range entries {
		kindStr := strField(entry, "kind")
		typeStr := strField(entry, "type")
		disk := strField(entry, "disk")
		relPath := strField(entry, "path")
		urlStr := strField(entry, "url")
		filename := cmp.Or(strField(entry, "filename"), strField(entry, "name"))
		mediaType := cmp.Or(strField(entry, "media_type"), strField(entry, "mime"), strField(entry, "mime_type"))

		var kind ai.AttachmentKind
		if kindStr != "" {
			kind = ai.AttachmentKind(kindStr)
		} else {
			switch typeStr {
			case "stored-image", "stored-document":
				kind = ai.AttachmentStorage
			case "remote-image", "remote-document":
				kind = ai.AttachmentURL
			default:
				if relPath != "" {
					kind = ai.AttachmentStorage
				} else if urlStr != "" {
					kind = ai.AttachmentURL
				} else {
					continue
				}
			}
		}

		if mediaType == "" {
			mediaType = mime.TypeByExtension(strings.ToLower(filepath.Ext(cmp.Or(relPath, filename))))
			if mediaType == "" {
				if strings.Contains(typeStr, "image") {
					mediaType = "image/jpeg"
				} else {
					mediaType = "application/octet-stream"
				}
			}
		}

		out = append(out, ai.Attachment{
			Kind:      kind,
			MediaType: mediaType,
			Filename:  filename,
			Disk:      disk,
			Path:      relPath,
			URL:       urlStr,
		})
	}
	if len(out) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("marshal attachments: %w", err)
	}
	s := string(b)
	return &s, nil
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func hasPendingLegacyApprovalState(rawPtr *string) (bool, error) {
	raw := strings.TrimSpace(derefStr(rawPtr))
	if raw == "" || raw == "null" {
		return false, nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || obj == nil {
		return false, fmt.Errorf("expected JSON object with pending array")
	}
	rawPending, ok := obj["pending"]
	if !ok {
		return false, fmt.Errorf("missing pending array")
	}
	pending, ok := rawPending.([]any)
	if !ok {
		return false, fmt.Errorf("pending field must be an array")
	}
	return len(pending) > 0, nil
}

// requiredLegacyPHPMigrations lists every migration from the final PHP Laravel 13 release (8ac9cc7).
// All must be applied before replacing the migrations table with native Laravel Go markers.
var requiredLegacyPHPMigrations = []string{
	"0001_01_01_000000_create_users_table",
	"0001_01_01_000001_create_cache_table",
	"0001_01_01_000002_create_jobs_table",
	"2024_01_01_000000_create_passkeys_table",
	"2025_08_14_170933_add_two_factor_columns_to_users_table",
	"2026_01_27_000001_create_teams_table",
	"2026_01_27_000002_add_current_team_id_to_users_table",
	"2026_05_31_033145_create_permission_tables",
	"2026_05_31_033335_create_audit_events_table",
	"2026_05_31_033335_create_team_settings_table",
	"2026_05_31_034659_add_teams_fields",
	"2026_05_31_083028_create_commodities_table",
	"2026_05_31_083031_create_farms_table",
	"2026_05_31_083034_create_production_units_table",
	"2026_05_31_083037_create_production_cycles_table",
	"2026_05_31_083042_create_production_plan_changes_table",
	"2026_05_31_083046_create_commodity_production_cycle_table",
	"2026_05_31_083144_create_production_cycle_production_unit_table",
	"2026_05_31_115345_create_media_table",
	"2026_05_31_115521_create_farm_activities_table",
	"2026_05_31_115524_create_farm_tasks_table",
	"2026_05_31_115529_create_whatsapp_intakes_table",
	"2026_06_07_112640_create_expense_categories_table",
	"2026_06_07_112651_create_budgets_table",
	"2026_06_07_112652_create_budget_lines_table",
	"2026_06_07_112653_create_funding_phases_table",
	"2026_06_07_112654_create_expenses_table",
	"2026_06_07_112655_create_external_transfers_table",
	"2026_06_07_112700_create_transfer_reconciliations_table",
	"2026_06_10_114946_create_investor_agreements_table",
	"2026_06_10_114947_create_approval_rules_table",
	"2026_06_10_114948_create_approval_requests_table",
	"2026_06_10_114949_create_investor_comments_table",
	"2026_06_10_115009_add_phase_five_investor_fields",
	"2026_06_11_064232_create_harvest_records_table",
	"2026_06_11_064233_create_sale_records_table",
	"2026_06_11_064234_create_distribution_records_table",
	"2026_07_25_075645_create_agent_conversations_table",
	"2026_10_01_120000_upgrade_ai_conversation_storage",
	"2026_11_01_070531_create_ai_summaries_table",
	"2026_11_01_081801_add_summary_types_to_ai_summaries_table",
	"2026_11_03_071235_create_report_artifacts_table",
	"2026_11_03_074312_extend_report_artifacts_for_activity_exports",
	"2026_11_03_083724_add_generation_status_to_report_artifacts",
	"2026_11_03_183212_sync_operator_field_work_permissions",
	"2026_11_06_063941_add_phone_identity_to_users_and_team_invitations",
	"2026_11_14_131750_add_platform_role_to_users_table",
	"2026_11_25_000001_add_enterprise_fields_to_units_and_cycles_table",
	"2026_11_25_000002_create_production_logs_table",
	"2026_11_25_000003_create_inventory_items_table",
	"2026_11_25_000004_create_inventory_movements_table",
	"2026_11_25_000005_create_health_events_table",
	"2026_11_27_210000_create_ai_usage_analytics_tables",
	"2026_11_28_145734_add_reminder_sent_at_to_farm_tasks_table",
	"2026_11_28_145739_create_workspace_notification_tables",
	"2026_11_28_152506_enable_row_security_for_workspace_notifications",
	"2026_12_03_120000_create_whatsapp_assistant_tables",
	"2026_12_04_180528_add_notification_center_and_preferences",
	"2026_12_06_080824_add_ai_classification_columns",
	"2026_12_18_125349_reclassify_whatsapp_assistant_ai_usage_events",
	"2026_12_19_121833_add_workspace_conversations_to_whatsapp_assistant_sessions_table",
}

// RequiredLegacyPHPMigrations returns a copy of the legacy PHP migrations required before cutover.
func RequiredLegacyPHPMigrations() []string {
	return slices.Clone(requiredLegacyPHPMigrations)
}

var requiredLegacyDomainTables = []string{
	"users",
	"password_reset_tokens",
	"passkeys",
	"teams",
	"team_members",
	"team_invitations",
	"audit_events",
	"team_settings",
	"ai_model_prices",
	"ai_usage_events",
	"push_subscriptions",
	"workspace_notifications",
	"notification_deliveries",
	"whatsapp_assistant_sessions",
	"whatsapp_inbound_events",
	"whatsapp_assistant_link_codes",
	"whatsapp_intakes",
	"ai_summaries",
	"report_artifacts",
	"commodities",
	"farms",
	"production_units",
	"production_cycles",
	"commodity_production_cycle",
	"production_cycle_production_unit",
	"production_plan_changes",
	"production_logs",
	"farm_activities",
	"farm_tasks",
	"inventory_items",
	"inventory_movements",
	"health_events",
	"expense_categories",
	"budgets",
	"budget_lines",
	"funding_phases",
	"expenses",
	"external_transfers",
	"transfer_reconciliations",
	"investor_agreements",
	"approval_rules",
	"approval_requests",
	"investor_comments",
	"harvest_records",
	"sale_records",
	"distribution_records",
}

var requiredLegacyDomainColumns = []struct {
	table  string
	column string
}{
	{table: "users", column: "two_factor_secret"},
	{table: "users", column: "current_team_id"},
	{table: "users", column: "phone"},
	{table: "users", column: "phone_verified_at"},
	{table: "users", column: "platform_role"},
	{table: "users", column: "notification_preferences"},
	{table: "users", column: "notifications_paused_until"},
	{table: "users", column: "notification_timezone"},
	{table: "team_invitations", column: "phone"},
	{table: "production_units", column: "water_source"},
	{table: "production_units", column: "housing_system"},
	{table: "production_cycles", column: "enterprise_subtype"},
	{table: "production_cycles", column: "breed_or_variety"},
	{table: "production_cycles", column: "initial_stock_count"},
	{table: "production_cycles", column: "current_stock_count"},
	{table: "production_cycles", column: "current_growth_stage"},
	{table: "farm_tasks", column: "reminder_sent_at"},
	{table: "workspace_notifications", column: "archived_at"},
	{table: "workspace_notifications", column: "snoozed_until"},
	{table: "whatsapp_assistant_sessions", column: "workspace_conversations"},
	{table: "whatsapp_intakes", column: "ai_triage"},
	{table: "ai_summaries", column: "type"},
	{table: "ai_summaries", column: "source_records"},
	{table: "ai_summaries", column: "source_snapshot"},
	{table: "ai_summaries", column: "generation_context"},
	{table: "ai_summaries", column: "guardrail_report"},
	{table: "approval_requests", column: "ai_risk_assessment"},
	{table: "health_events", column: "ai_assessment"},
	{table: "report_artifacts", column: "filters"},
	{table: "report_artifacts", column: "status"},
	{table: "report_artifacts", column: "failure_message"},
	{table: "report_artifacts", column: "generated_at"},
}

func validateLegacySchemaCompleteness(ctx context.Context, recordedMigrations []string) error {
	recordedSet := make(map[string]struct{}, len(recordedMigrations))
	for _, name := range recordedMigrations {
		recordedSet[name] = struct{}{}
	}
	var missingMigrations []string
	for _, req := range requiredLegacyPHPMigrations {
		if _, ok := recordedSet[req]; !ok {
			missingMigrations = append(missingMigrations, req)
		}
	}
	if len(missingMigrations) > 0 {
		return fmt.Errorf(
			"ops:upgrade-php-schema: missing required legacy PHP migration(s) (%s); run `php artisan migrate --force` on the final PHP release before cutover",
			strings.Join(missingMigrations, ", "),
		)
	}

	var missingTables []string
	for _, tbl := range requiredLegacyDomainTables {
		exists, err := schema.HasTable(ctx, tbl)
		if err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: check table %s: %w", tbl, err)
		}
		if !exists {
			missingTables = append(missingTables, tbl)
		}
	}
	if len(missingTables) > 0 {
		return fmt.Errorf(
			"ops:upgrade-php-schema: missing required legacy table(s) (%s); ensure all PHP migrations have completed before cutover",
			strings.Join(missingTables, ", "),
		)
	}

	var missingColumns []string
	for _, c := range requiredLegacyDomainColumns {
		exists, err := schema.HasColumn(ctx, c.table, c.column)
		if err != nil {
			return fmt.Errorf("ops:upgrade-php-schema: check column %s.%s: %w", c.table, c.column, err)
		}
		if !exists {
			missingColumns = append(missingColumns, c.table+"."+c.column)
		}
	}
	if len(missingColumns) > 0 {
		return fmt.Errorf(
			"ops:upgrade-php-schema: missing required legacy column(s) (%s); ensure all PHP migrations have completed before cutover",
			strings.Join(missingColumns, ", "),
		)
	}

	return nil
}
