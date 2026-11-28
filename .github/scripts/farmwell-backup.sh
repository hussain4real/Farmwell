#!/usr/bin/env bash
set -euo pipefail
umask 077

: "${PGHOST:?}" "${PGDATABASE:?}" "${PGUSER:?}" "${BACKUP_ARCHIVE_PASSWORD:?}"
case "${FARMWELL_BACKUP_DATABASE_PROFILE:-postgres}" in
    postgres) export FARMWELL_DUMP_SCHEMA='' FARMWELL_DUMP_RLS=''; check_rls=false ;;
    supabase) export FARMWELL_DUMP_SCHEMA='--schema=public' FARMWELL_DUMP_RLS='--enable-row-security'; check_rls=true ;;
    *) echo 'Unknown backup database profile.' >&2; exit 1 ;;
esac
php -r 'exit(ZipArchive::isEncryptionMethodSupported(ZipArchive::EM_AES_256) ? 0 : 1);'
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export FARMWELL_BACKUP_SOURCE="$work/source" FARMWELL_BACKUP_TEMP="$work/spatie"
mkdir -p "$FARMWELL_BACKUP_SOURCE/media"

# Export the media inventory and database dump from the same PostgreSQL snapshot.
psql -XqAt -v ON_ERROR_STOP=1 -v check_rls="$check_rls" > "$work/media.jsonl" <<'SQL'
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
\if :check_rls
DO $visibility$
DECLARE
    inaccessible regclass;
BEGIN
    SELECT c.oid::regclass INTO inaccessible
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND row_security_active(c.oid)
      AND (EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid AND NOT p.polpermissive AND p.polcmd IN ('*', 'r'))
           OR NOT EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid AND p.polpermissive AND p.polcmd IN ('*', 'r')
                          AND p.polroles = ARRAY[0::oid]
                          AND pg_get_expr(p.polqual, c.oid) = format('(CURRENT_USER = %L::name)', current_user)))
    LIMIT 1;
    IF inaccessible IS NOT NULL THEN
        RAISE EXCEPTION 'Cannot verify full backup visibility for %', inaccessible;
    END IF;
END $visibility$;
\endif
SELECT pg_export_snapshot() AS snapshot \gset
\setenv FARMWELL_PG_SNAPSHOT :snapshot
\! pg_dump ${FARMWELL_DUMP_SCHEMA:+"$FARMWELL_DUMP_SCHEMA"} ${FARMWELL_DUMP_RLS:+"$FARMWELL_DUMP_RLS"} --snapshot="$FARMWELL_PG_SNAPSHOT" --format=custom --file="$FARMWELL_BACKUP_SOURCE/database.dump" && touch "$FARMWELL_BACKUP_TEMP.dump-complete"
SELECT json_build_array(id, file_name, size) FROM public.media WHERE disk = 'farmwell_private';
COMMIT;
SQL
[[ -f "$FARMWELL_BACKUP_TEMP.dump-complete" ]]
case "${FARMWELL_BACKUP_DISK:?}" in
    r2)
        : "${AWS_ENDPOINT:?}" "${AWS_BUCKET:?}" "${AWS_ACCESS_KEY_ID:?}" "${AWS_SECRET_ACCESS_KEY:?}"
        : "${BACKUP_R2_ENDPOINT:?}" "${BACKUP_R2_BUCKET:?}" "${BACKUP_R2_ACCESS_KEY_ID:?}" "${BACKUP_R2_SECRET_ACCESS_KEY:?}"
        if [[ "$AWS_BUCKET" == "$BACKUP_R2_BUCKET" ]]; then
            echo 'Use a dedicated backup bucket.' >&2
            exit 1
        fi
        aws --endpoint-url "$AWS_ENDPOINT" s3 sync "s3://$AWS_BUCKET/" "$FARMWELL_BACKUP_SOURCE/media/" --only-show-errors
        ;;
    local)
        : "${FARMWELL_PRIVATE_ROOT:?}" "${FARMWELL_BACKUP_ROOT:?}"
        rsync -r -- "$FARMWELL_PRIVATE_ROOT/" "$FARMWELL_BACKUP_SOURCE/media/"
        ;;
    *) echo 'Expected local or r2 backup disk.' >&2; exit 1 ;;
esac

php .github/scripts/verify-backup-source.php "$FARMWELL_BACKUP_SOURCE/media" "$work/media.jsonl"
archive="$(date -u +%Y-%m-%d-%H-%M-%S).zip"
php artisan backup:run --no-interaction --filename="$archive"
php artisan backup:monitor --no-interaction
if [[ "${FARMWELL_BACKUP_RESTORE_DRILL:-false}" == true ]]; then
    if [[ "$FARMWELL_BACKUP_DISK" == r2 ]]; then
        AWS_ACCESS_KEY_ID="$BACKUP_R2_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$BACKUP_R2_SECRET_ACCESS_KEY" \
            aws --endpoint-url "$BACKUP_R2_ENDPOINT" s3 cp \
            "s3://$BACKUP_R2_BUCKET/Farmwell/$archive" "$work/downloaded.zip" --only-show-errors
    else
        cp "$FARMWELL_BACKUP_ROOT/Farmwell/$archive" "$work/downloaded.zip"
    fi
    bash .github/scripts/restore-backup.sh "$work/downloaded.zip" "$FARMWELL_BACKUP_SOURCE"
fi
php artisan backup:clean --no-interaction
