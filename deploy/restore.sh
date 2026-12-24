#!/usr/bin/env bash
# Restore a backup into an empty database and an empty attachment directory.
# It starts nothing. See docs/guides/deployment.md for what to check afterwards.
set -euo pipefail
umask 077

fail() {
    printf 'restore.sh: %s\n' "$*" >&2
    exit 1
}

usage='Usage: restore.sh BACKUP_DIRECTORY --grants FILE | --no-grants'
[[ $# -ge 2 && -d "$1" ]] || fail "$usage"
backup=$(cd -- "$1" && pwd -P)
case "$2" in
    --grants) [[ $# == 3 && -f "$3" ]] || fail "$usage" ;;
    --no-grants) [[ $# == 2 ]] || fail "$usage" ;;
    *) fail "$usage" ;;
esac
grants=${3:-}
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
read -ra runner <<<"${CHARLOTTE_PG_EXEC:-}"
login=(-U "${PGUSER:-charlotte}" -d "${PGDATABASE:-charlotte}")

query() { ${runner[@]+"${runner[@]}"} psql "${login[@]}" -XAtq -v ON_ERROR_STOP=1 -c "$1" </dev/null; }
sha256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
field() { sed -n "s/^$1=//p" "$backup/MANIFEST"; }

[[ -f "$backup/MANIFEST" && -f "$backup/SHA256SUMS" ]] || fail "This is not a complete backup"
(cd -- "$backup" && sha256 -c SHA256SUMS >/dev/null) || fail "The backup is damaged"
for file in MANIFEST database.dump files.sha256; do
    grep -q "  $file\$" "$backup/SHA256SUMS" || fail "The backup is damaged"
done
schema=$(field schema)
latest=0
for file in "$here"/../db/migration/V*__*.sql; do
    number=${file##*/V}
    number=${number%%__*}
    if ((number > latest)); then latest=$number; fi
done
((schema <= latest)) || fail "The backup has schema V$schema. Use release $(field version) or newer"
if [[ -n "$grants" ]]; then
    # A list that was cut short would silently take rights away.
    [[ "$(tail -n 1 "$grants")" == $'end\t\t\t'"$(($(wc -l <"$grants") - 1))" ]] || fail "The list of rights is incomplete"
fi

[[ "$(query "SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace")" == 0 ]] ||
    fail "The database is not empty"
store=${CHARLOTTE_FILES:-}
if [[ "$(field store)" == external ]]; then
    [[ "$store" == external ]] || fail "The attachments are in S3. Restore the bucket, then set CHARLOTTE_FILES=external"
else
    [[ -d "$store" && -z "$(ls -A -- "$store")" ]] || fail "Set CHARLOTTE_FILES to an empty attachment directory"
    # The directory was empty, so everything in it came from this run.
    trap 'find "$store" -mindepth 1 -delete' EXIT
    tar -xf "$backup/files.tar" -C "$store"
    if [[ -s "$backup/files.sha256" ]]; then
        (cd -- "$store" && sha256 -c "$backup/files.sha256" >/dev/null) || fail "An attachment is missing or changed"
    fi
fi

# One transaction: queued work is never visible before it has been held back.
# If any part of the stream fails, COMMIT is never sent and nothing remains.
{
    printf '\\o /dev/null\nBEGIN;\n'
    ${runner[@]+"${runner[@]}"} pg_restore --no-owner --no-privileges -f - <"$backup/database.dump"
    printf '\nSET search_path = public;\nCREATE TEMP TABLE grants(kind text, tenant text, id text, value text) ON COMMIT DROP;\n'
    if [[ -n "$grants" ]]; then
        printf 'COPY grants FROM stdin;\n'
        cat -- "$grants"
        printf '\\.\n'
    fi
    cat -- "$here/restore.sql"
    printf '\nCOMMIT;\n'
} | ${runner[@]+"${runner[@]}"} psql "${login[@]}" -XAtq -v ON_ERROR_STOP=1 -f -

[[ "$(query "SELECT count(*) FROM attachments WHERE state <> 'expired'")" == "$(field files)" ]] ||
    fail "The database does not match the backup"
trap - EXIT
query 'ANALYZE' >/dev/null
printf 'Restored schema V%s from %s. Nothing was started.\n' "$schema" "$(field created)"
if ((schema < latest)); then printf 'Migrate to V%s before you start this release.\n' "$latest"; fi
if [[ -z "$grants" ]]; then printf 'Rights withdrawn after the backup are valid again. Check them before you start.\n'; fi
