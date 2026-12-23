#!/usr/bin/env bash
# Local, synthetic PostgreSQL for one physical Charlotte worktree.
set -euo pipefail
umask 077

fail() {
    printf 'db.sh: %s\n' "$*" >&2
    exit 1
}

if [[ $# != 1 ]]; then
    fail "Usage: bash deploy/db.sh up|migrate|validate|url|psql|down"
fi
case "$1" in
    up|migrate|validate|url|psql|down) action=$1 ;;
    *) fail "Unknown command: $1" ;;
esac

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
root=$(cd -- "$deploy_dir/.." && pwd -P)
# Tests may redirect HOME. Resolve the account's real workspace independently.
account_dir=$(python3 -B -c 'import os, pwd; print(pwd.getpwuid(os.getuid()).pw_dir)')
account_dir=$(cd -- "$account_dir" && pwd -P)
workspace="$account_dir/workspace"

physical_dir() {
    [[ -d "$1" && "$(cd -- "$1" && pwd -P)" == "$1" ]] ||
        fail "Expected a physical directory: $1"
}

ensure_dir() {
    if [[ ! -d "$1" ]]; then
        ensure_dir "${1%/*}"
        mkdir -p -- "$1"
    fi
    physical_dir "$1"
}

physical_dir "$workspace"
[[ "$root" == "$workspace/"* ]] || fail "Use an isolated worktree inside $workspace"
source "$deploy_dir/versions.sh"

digest=$(printf '%s' "$root" | shasum -a 256)
slug=${root##*/}
slug=${slug//[^a-zA-Z0-9_-]/-}
task="${slug:0:24}-${digest:0:16}"
network="charlotte-$task-net"
postgres="charlotte-$task-postgres"
flyway="charlotte-$task-flyway"
owner="io.charlotte.local-db.worktree"
state="$root/.local/db"
password_file="$state/password"
data="$workspace/tests/charlotte/$task/docker/postgres"
target=/var/lib/postgresql/data
db=charlotte

docker_cmd=(docker --config "${DOCKER_CONFIG:-$account_dir/.docker}")
context=$("${docker_cmd[@]}" context show)
docker_cmd+=(--context "$context")
endpoint=$("${docker_cmd[@]}" context inspect "$context" --format '{{.Endpoints.docker.Host}}')
[[ "$endpoint" == unix:///* && -S "${endpoint#unix://}" ]] ||
    fail "Use a local Docker context with a Unix socket"

container_id() {
    local name=$1 id label
    id=$("${docker_cmd[@]}" container ls -aq --no-trunc --filter "name=^/$name$") || return 1
    if [[ -n "$id" ]]; then
        label=$("${docker_cmd[@]}" container inspect --format "{{index .Config.Labels \"$owner\"}}" "$id") || return 1
        [[ "$label" == "$root" ]] || fail "Container belongs to another environment: $name"
    fi
    printf '%s' "$id"
}

network_id() {
    local id label
    id=$("${docker_cmd[@]}" network ls -q --no-trunc --filter "name=^$network$") || return 1
    if [[ -n "$id" ]]; then
        label=$("${docker_cmd[@]}" network inspect --format "{{index .Labels \"$owner\"}}" "$id") || return 1
        [[ "$label" == "$root" ]] || fail "Network belongs to another environment: $network"
    fi
    printf '%s' "$id"
}

load_password() {
    physical_dir "$state"
    [[ -f "$password_file" && ! -L "$password_file" ]] || fail "Missing local database password; run up"
    password=$(<"$password_file")
    [[ "$password" =~ ^[0-9a-f]{64}$ ]] || fail "Invalid local database password"
}

check_mount() {
    physical_dir "$data"
    local actual
    actual=$("${docker_cmd[@]}" container inspect --format '{{range .Mounts}}{{printf "%s|%s|%s|%t\n" .Type .Source .Destination .RW}}{{end}}' "$pg_id")
    [[ "$actual" == "bind|$data|$target|true" ]] || fail "Unexpected PostgreSQL mount"
}

check_port() {
    local binding
    binding=$("${docker_cmd[@]}" container port "$pg_id" 5432/tcp)
    [[ "$binding" =~ ^127\.0\.0\.1:([1-9][0-9]*)$ ]] || fail "Expected a loopback PostgreSQL port"
    port=${BASH_REMATCH[1]}
}

run_psql() {
    PGPASSWORD="$password" "${docker_cmd[@]}" container exec -i --env PGPASSWORD --env PGCONNECT_TIMEOUT=3 \
        "$pg_id" psql -X -w -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$db" -d "$db" "$@"
}

require_db() {
    pg_id=$(container_id "$postgres")
    net_id=$(network_id)
    [[ -n "$pg_id" && -n "$net_id" ]] || fail "Run up first"
    check_mount
    check_port
    load_password
}

case "$action" in
    up)
        pg_id=$(container_id "$postgres")
        net_id=$(network_id)
        ensure_dir "$data"
        ensure_dir "$state"
        if [[ ! -e "$password_file" ]]; then
            [[ ! -L "$password_file" && -z "$pg_id" && -z "$(ls -A -- "$data")" ]] ||
                fail "Existing database requires its original password"
            password=$(openssl rand -hex 32)
            (set -C; printf '%s\n' "$password" > "$password_file")
        fi
        load_password
        if [[ -z "$net_id" ]]; then
            # A busy host can run out of default address pools. Any free block will do.
            net_id=$("${docker_cmd[@]}" network create --label "$owner=$root" \
                ${CHARLOTTE_DB_SUBNET:+--subnet "$CHARLOTTE_DB_SUBNET"} "$network")
        fi
        if [[ -z "$pg_id" ]]; then
            pg_id=$(POSTGRES_PASSWORD="$password" "${docker_cmd[@]}" container create \
                --name "$postgres" --label "$owner=$root" --network "$net_id" \
                --publish 127.0.0.1::5432 --mount "type=bind,source=$data,target=$target" \
                --env POSTGRES_USER="$db" --env POSTGRES_DB="$db" --env POSTGRES_PASSWORD \
                "$POSTGRES_IMAGE" -c max_connections=300)
        fi
        check_mount
        if [[ "$("${docker_cmd[@]}" container inspect --format '{{.State.Running}}' "$pg_id")" != true ]]; then
            "${docker_cmd[@]}" container start "$pg_id" >/dev/null
        fi
        check_port
        for attempt in {1..60}; do
            if run_psql -Atqc 'SELECT 1' </dev/null >/dev/null 2>&1; then
                printf 'PostgreSQL ready on 127.0.0.1:%s (data: %s)\n' "$port" "$data" >&2
                exit 0
            fi
            [[ "$("${docker_cmd[@]}" container inspect --format '{{.State.Running}}' "$pg_id")" == true ]] ||
                fail "PostgreSQL exited during startup"
            sleep 1
        done
        fail "PostgreSQL did not become ready"
        ;;
    migrate|validate)
        require_db
        migrations="$root/db/migration"
        physical_dir "$migrations"
        FLYWAY_PASSWORD="$password" "${docker_cmd[@]}" run --rm --name "$flyway" --label "$owner=$root" \
            --network "$net_id" --mount "type=bind,source=$migrations,target=/flyway/sql,readonly" \
            --env FLYWAY_URL="jdbc:postgresql://$postgres:5432/$db" --env FLYWAY_USER="$db" \
            --env FLYWAY_PASSWORD --env FLYWAY_LOCATIONS=filesystem:/flyway/sql \
            "$FLYWAY_IMAGE" "$action"
        ;;
    url)
        require_db
        printf 'postgresql://%s:%s@127.0.0.1:%s/%s?sslmode=disable\n' "$db" "$password" "$port" "$db"
        ;;
    psql)
        require_db
        run_psql
        ;;
    down)
        flyway_id=$(container_id "$flyway")
        pg_id=$(container_id "$postgres")
        net_id=$(network_id)
        if [[ -n "$flyway_id" ]]; then
            "${docker_cmd[@]}" container rm -f "$flyway_id" >/dev/null
        fi
        if [[ -n "$pg_id" ]]; then
            "${docker_cmd[@]}" container stop "$pg_id" >/dev/null
            "${docker_cmd[@]}" container rm "$pg_id" >/dev/null
        fi
        if [[ -n "$net_id" ]]; then
            "${docker_cmd[@]}" network rm "$net_id" >/dev/null
        fi
        # Preserve the bind-mounted cluster and its password for subsequent up.
        ;;
esac
