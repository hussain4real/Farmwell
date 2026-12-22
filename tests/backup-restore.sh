#!/usr/bin/env bash
# Uses a disposable PostgreSQL cluster listening only on its own Unix socket.
set -euo pipefail
umask 077
FARMWELL_BIN="${FARMWELL_BIN:-./farmwell}"
if [[ ! -x "$FARMWELL_BIN" ]]; then
    echo "Expected executable Farmwell binary at $FARMWELL_BIN" >&2
    exit 1
fi
work=$(mktemp -d)
export PATH="${PG_BINDIR:-$(pg_config --bindir)}:$PATH"
export PGHOST="$work" PGPORT=5432 PGDATABASE=farmwell_source PGUSER=drill
export PGSSLMODE=disable PGPASSWORD= DB_CONNECTION=pgsql DB_HOST="$work" DB_PORT=5432 DB_USERNAME=drill DB_PASSWORD= DB_DATABASE="$PGDATABASE"
export DATABASE_URL="postgres://$PGUSER@/$PGDATABASE?host=$work&port=$PGPORT&sslmode=disable"
export DB_URL="$DATABASE_URL"
export APP_ENV=testing CACHE_STORE=array FARMWELL_BACKUP_DISK=local
export FARMWELL_BACKUP_DATABASE_PROFILE="${1:-postgres}"
export FARMWELL_PRIVATE_ROOT="$work/private" FARMWELL_BACKUP_ROOT="$work/vault"
export BACKUP_ARCHIVE_PASSWORD="$(openssl rand -hex 32)"
export FARMWELL_BACKUP_RESTORE_DRILL=true FARMWELL_RESTORE_TEAM=drill
export FARMWELL_BIN
cleanup() {
    pg_ctl -D "$work/cluster" -m immediate stop >/dev/null 2>&1 || true
    rm -rf -- "$work"
}
trap cleanup EXIT
initdb -D "$work/cluster" -U drill -A trust >/dev/null
pg_ctl -D "$work/cluster" -l "$work/postgres.log" -o "-k '$work' -c listen_addresses='' -p 5432" -w start >/dev/null
createdb farmwell_source
createdb farmwell_restored
if [[ "$FARMWELL_BACKUP_DATABASE_PROFILE" == supabase ]]; then
    psql -Xq -v ON_ERROR_STOP=1 -c 'CREATE ROLE anon; CREATE ROLE authenticated; CREATE ROLE farmwell_production_app LOGIN; CREATE ROLE farmwell_production_backup LOGIN;'
fi
"$FARMWELL_BIN" migrate --force --no-interaction >/dev/null
mkdir -p "$FARMWELL_PRIVATE_ROOT/1" "$work/recovered"
printf 'private drill receipt\n' > "$FARMWELL_PRIVATE_ROOT/1/receipt.txt"
psql -Xq -v ON_ERROR_STOP=1 <<'SQL'
INSERT INTO teams (name, slug) VALUES ('Drill', 'drill');
INSERT INTO farms (team_id, name, farm_type) VALUES (1, 'Recovery farm', 'crop');
INSERT INTO users (name, email, password) VALUES ('Drill', 'drill@example.test', 'disabled');
INSERT INTO report_artifacts (team_id, generated_by_id, farm_id, type, period_start, period_end, document, status)
VALUES (1, 1, 1, 'sales_log', '2026-10-01', '2026-10-31', 'ZHJpbGw=', 'ready');
INSERT INTO media (model_type, model_id, collection_name, name, file_name, disk, size, manipulations, custom_properties, generated_conversions, responsive_images)
VALUES ('App\Models\Farm', 1, 'evidence', 'receipt', 'receipt.txt', 'farmwell_private', 22, '{}', '{}', '{}', '{}');
SQL
backup_user=$PGUSER
if [[ "$FARMWELL_BACKUP_DATABASE_PROFILE" == supabase ]]; then
    backup_user=farmwell_production_backup
    psql -Xq -v ON_ERROR_STOP=1 <<'SQL'
GRANT SELECT ON ALL TABLES IN SCHEMA public TO farmwell_production_backup;
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO farmwell_production_backup;
GRANT INSERT, SELECT ON workspace_notifications TO farmwell_production_app;
GRANT USAGE ON SEQUENCE workspace_notifications_id_seq TO farmwell_production_app;
SET ROLE farmwell_production_app;
INSERT INTO workspace_notifications(team_id, user_id, kind, event_key, subject_id, context) VALUES (1, 1, 'task.reminder', 'release-proof', 1, '{}');
RESET ROLE;
GRANT SELECT ON workspace_notifications TO anon, authenticated;
SQL
    for browser_role in anon authenticated; do
        [[ "$(psql -XqAt -v ON_ERROR_STOP=1 -c "SET ROLE $browser_role; SELECT count(*) FROM workspace_notifications")" == 0 ]]
    done
    psql -Xq -c 'CREATE POLICY hidden_rows ON workspace_notifications AS RESTRICTIVE FOR SELECT USING (false)'
    if PGUSER="$backup_user" bash .github/scripts/farmwell-backup.sh > "$work/partial-visibility.log" 2>&1; then
        echo 'Backup accepted a policy that hides notification rows.' >&2; exit 1
    fi
    grep -q 'Cannot verify full backup visibility' "$work/partial-visibility.log"
    psql -Xq -c 'DROP POLICY hidden_rows ON workspace_notifications'
fi
if "$FARMWELL_BIN" backup:monitor --no-interaction > /dev/null 2>&1; then
    echo 'An empty backup destination passed monitoring.' >&2; exit 1
fi
PGUSER="$backup_user" bash .github/scripts/farmwell-backup.sh
archives=("$FARMWELL_BACKUP_ROOT"/Farmwell/*.zip)
[[ ${#archives[@]} == 1 && -s "${archives[0]}" ]]
node --input-type=module -e '
    import { extractBackup } from "./.github/scripts/extract-backup.mjs";
    await extractBackup({
        archivePath: process.argv[1],
        destination: process.argv[2],
        password: process.env.BACKUP_ARCHIVE_PASSWORD ?? "",
    });
' "${archives[0]}" "$work/recovered"
restore_scope=()
if [[ "$FARMWELL_BACKUP_DATABASE_PROFILE" == supabase ]]; then
    restore_scope+=(--schema=public)
fi
pg_restore "${restore_scope[@]}" --exit-on-error --single-transaction --no-owner --no-privileges --dbname=farmwell_restored "$work/recovered/database.dump"
if [[ "$FARMWELL_BACKUP_DATABASE_PROFILE" == supabase ]]; then
    [[ "$(psql -XAt -d farmwell_restored -c "SELECT count(*) FROM workspace_notifications WHERE event_key='release-proof'")" == 1 ]]
fi
query="SELECT f.name, m.id || '/' || m.file_name, m.size FROM farms f JOIN media m ON m.model_id = f.id WHERE f.team_id = 1 AND m.disk = 'farmwell_private'"
[[ "$(psql -XAt -d farmwell_restored -c "$query")" == 'Recovery farm|1/receipt.txt|22' ]]
[[ "$(psql -XAt -c 'SELECT count(*) FROM migrations')" == "$(psql -XAt -d farmwell_restored -c 'SELECT count(*) FROM migrations')" ]]
[[ "$(psql -XAt -d farmwell_restored -c "SELECT convert_from(decode(document, 'base64'), 'UTF8') FROM report_artifacts WHERE status = 'ready' AND farm_id = 1")" == drill ]]
cmp "$FARMWELL_PRIVATE_ROOT/1/receipt.txt" "$work/recovered/media/1/receipt.txt"
if BACKUP_ARCHIVE_PASSWORD=incorrect node .github/scripts/extract-backup.mjs "${archives[0]}" "$work/rejected" "$work/recovered" > "$work/rejected.log" 2>&1; then
    echo 'Restore verification accepted an incorrect archive password.' >&2; exit 1
fi
printf 'changed receipt bytes\n' > "$work/recovered/media/1/receipt.txt"
if node .github/scripts/extract-backup.mjs "${archives[0]}" "$work/rejected" "$work/recovered" > "$work/rejected.log" 2>&1; then
    echo 'Restore verification accepted changed source bytes.' >&2; exit 1
fi
stale="$FARMWELL_BACKUP_ROOT/Farmwell/2000-01-01-00-00-00.zip"
mv "${archives[0]}" "$stale"
if "$FARMWELL_BIN" backup:monitor --no-interaction > /dev/null 2>&1; then
    echo 'A stale backup passed monitoring.' >&2; exit 1
fi
cp "$stale" "${archives[0]}"
"$FARMWELL_BIN" backup:clean --no-interaction >/dev/null
[[ -s "${archives[0]}" && ! -e "$stale" ]]
printf 'truncated' > "$FARMWELL_PRIVATE_ROOT/1/receipt.txt"
if bash .github/scripts/farmwell-backup.sh > "$work/incomplete.log" 2>&1; then
    echo 'An incomplete media copy passed verification.' >&2; exit 1
fi
grep -q 'Missing or incomplete file for media record' "$work/incomplete.log"
echo 'Restore drill passed: encrypted archive, schema, farm, report payload, media row and exact private file bytes.'
