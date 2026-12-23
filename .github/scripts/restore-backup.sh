#!/usr/bin/env bash
# Restore only to a disposable Unix-socket PostgreSQL cluster; never boot the app or workers.
set -euo pipefail
umask 077
: "${BACKUP_ARCHIVE_PASSWORD:?}"
profile=${FARMWELL_BACKUP_DATABASE_PROFILE:-postgres}
case "$profile" in
    postgres|supabase) ;;
    *) echo 'Unknown backup database profile.' >&2; exit 1 ;;
esac
archive=${1:?}
source=${2:?}
work=$(mktemp -d)
export PATH="${PG_BINDIR:-$(pg_config --bindir)}:$PATH"
export PGHOST="$work" PGPORT=5432 PGDATABASE=farmwell_recovery PGUSER=drill
export PGSSLMODE=disable PGPASSWORD= PGSERVICEFILE=/dev/null
unset PGHOSTADDR PGOPTIONS PGSERVICE
cleanup() {
    pg_ctl -D "$work/cluster" -m immediate stop >/dev/null 2>&1 || true
    rm -rf -- "$work"
}
trap cleanup EXIT
mkdir "$work/recovered"
node .github/scripts/extract-backup.mjs "$archive" "$work/recovered" "$source"
initdb -D "$work/cluster" -U drill -A trust >/dev/null
pg_ctl -D "$work/cluster" -l "$work/postgres.log" -o "-k '$work' -c listen_addresses='' -p 5432" -w start >/dev/null
createdb "$PGDATABASE"
restore_database() {
    local dump="$work/recovered/database.dump"
    if [[ "$profile" == postgres ]]; then
        pg_restore --exit-on-error --single-transaction --no-owner --no-privileges --dbname="$PGDATABASE" "$dump"
        return
    fi

    local section
    for section in pre-data data post-data; do
        pg_restore --exit-on-error --schema=public --no-owner --no-privileges --no-comments \
            --section="$section" --file="$work/$section.sql" "$dump" || return
    done
    # Supabase can add a private column option that standard PostgreSQL rejects.
    sed -E '/^ALTER TABLE ONLY public\.[[:alnum:]_]+ ALTER COLUMN [[:alnum:]_]+ SET \(pg_attver=[[:digit:]]+\);$/d' \
        "$work/pre-data.sql" > "$work/portable-pre-data.sql" || return
    psql -Xq -v ON_ERROR_STOP=1 --single-transaction \
        -f "$work/portable-pre-data.sql" -f "$work/data.sql" -f "$work/post-data.sql"
}

restore_database > "$work/restore.log" 2>&1 || {
    echo 'Database restoration failed; no application or worker was started.' >&2
    exit 1
}
psql -XqAt -v ON_ERROR_STOP=1 > "$work/media.jsonl" <<'SQL'
SELECT json_build_array(id, file_name, size) FROM public.media WHERE disk = 'farmwell_private';
SQL
node .github/scripts/verify-backup-source.mjs "$work/recovered/media" "$work/media.jsonl"
if [[ -n "${FARMWELL_RESTORE_TEAM:-}" ]]; then
    psql -XqAt -v ON_ERROR_STOP=1 -v team="$FARMWELL_RESTORE_TEAM" <<'SQL'
SELECT EXISTS(SELECT 1 FROM teams WHERE slug = :'team' AND deleted_at IS NULL) AS team_exists \gset
\if :team_exists
SELECT json_build_object(
    'team_id', t.id,
    'members', (SELECT count(*) FROM team_members WHERE team_id = t.id),
    'memberships', (SELECT json_agg(json_build_object('user_id', u.id, 'role', tm.role, 'phone_verified', to_jsonb(u)->>'phone_verified_at' IS NOT NULL) ORDER BY u.id) FROM team_members tm JOIN users u ON u.id = tm.user_id WHERE tm.team_id = t.id),
    'verified_phone_members', (SELECT count(*) FROM team_members tm JOIN users u ON u.id = tm.user_id WHERE tm.team_id = t.id AND to_jsonb(u)->>'phone' IS NOT NULL AND to_jsonb(u)->>'phone_verified_at' IS NOT NULL),
    'farms', (SELECT count(*) FROM farms WHERE team_id = t.id),
    'activities', (SELECT count(*) FROM farm_activities WHERE team_id = t.id),
    'activity_ids', (SELECT json_agg(id ORDER BY id) FROM farm_activities WHERE team_id = t.id),
    'photo_ids', (SELECT json_agg(m.id ORDER BY m.id) FROM media m JOIN farm_activities a ON a.id = m.model_id WHERE m.model_type = 'App\Models\FarmActivity' AND m.collection_name = 'evidence' AND m.mime_type LIKE 'image/%' AND a.team_id = t.id),
    'diary_photos', (SELECT count(*) FROM media m JOIN farm_activities a ON a.id = m.model_id WHERE m.model_type = 'App\Models\FarmActivity' AND m.collection_name = 'evidence' AND m.mime_type LIKE 'image/%' AND a.team_id = t.id)
) FROM teams t WHERE t.slug = :'team';
\else
\quit 1
\endif
SQL
fi
echo 'Restore passed: downloaded encrypted archive, identical database dump and private file hashes, complete PostgreSQL restore and media inventory.'
