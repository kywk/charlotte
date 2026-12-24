#!/usr/bin/env bash
# Install a release package on empty databases, once per way to deploy it, and
# file, work and follow a case through the embedded workbench.
set -euo pipefail
umask 077

fail() {
    printf 'smoke.sh: %s\n' "$*" >&2
    exit 1
}

[[ $# -ge 1 && -f "$1" ]] || fail "Usage: bash deploy/smoke.sh PACKAGE.tar.gz [compose-single|compose-split|compose-clamd|compose-versions|systemd-single|systemd-split ...]"
package=$(cd -- "$(dirname -- "$1")" && pwd -P)/${1##*/}
shift
[[ $# -gt 0 ]] || set -- compose-single compose-split systemd-single systemd-split
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
account_dir=$(python3 -B -c 'import os, pwd; print(pwd.getpwuid(os.getuid()).pw_dir)')
workspace="$(cd -- "$account_dir" && pwd -P)/workspace"
[[ "$root" == "$workspace/"* ]] || fail "Use an isolated worktree inside $workspace"
[[ -d "$root/web/node_modules/@playwright" ]] || fail "Run npm ci --prefix web first"
case "$(docker version --format '{{.Server.Arch}}')" in
    arm64) [[ "$package" == *-linux-arm64.tar.gz ]] || fail "This Docker host needs the arm64 package" ;;
    amd64) [[ "$package" == *-linux-amd64.tar.gz ]] || fail "This Docker host needs the amd64 package" ;;
esac
digest=$(printf '%s' "$root" | shasum -a 256)
task="smoke-${digest:0:10}"
state="$workspace/tests/charlotte/$task"

cleanup() {
    local status=$?
    trap - EXIT
    set +e
    compose logs --no-color >"$dir/containers.log" 2>&1
    if [[ "$scenario" == systemd-* ]]; then compose exec -T systemd journalctl --no-pager >"$dir/journal.log" 2>&1; fi
    compose down --timeout 60 >>"$dir/compose.log" 2>&1
    # Only the logs stay. Everything else was created by this run.
    rm -rf -- "$dir/data" "$dir/config" "$dir/package" "$dir/browser"
    if [[ $status == 0 ]]; then printf '%s: passed\n' "$scenario" >&3; else printf '%s: FAILED, see %s\n' "$scenario" "$dir" >&3; fi
    exit "$status"
}

compose() {
    docker compose --project-directory "$release/compose" -p "charlotte-$task-$scenario" \
        -f "$release/compose/compose.yaml" ${extra:+-f "$extra"} -f "$dir/override.yaml" "$@"
}

ready() {
    for _ in {1..40}; do
        if curl -fs -o /dev/null "$BASE_URL/readyz"; then return; fi
        sleep 1
    done
    fail "$scenario is not ready"
}

jobs() {
    local seen
    seen=$(compose exec -T postgres psql -h 127.0.0.1 -U charlotte -Atc "
        SELECT string_agg(concat_ws(':', kind, status, generation), ' ' ORDER BY kind) FROM jobs
        WHERE tenant_id = 'smoke' AND kind IN ('log_investigation', 'scan_attachment')" 2>&1)
    [[ "$seen" == "log_investigation:completed:1 scan_attachment:completed:1" ]] || fail "Unexpected jobs: $seen"
}

on_host() { compose exec -T systemd "$@"; }

# Back up, then restore into directories that never held any data.
recover() {
    CHARLOTTE_PG_EXEC="docker compose --project-directory $release/compose -p charlotte-$task-$scenario -f $release/compose/compose.yaml -f $dir/override.yaml exec -T postgres"
    export CHARLOTTE_PG_EXEC
    mkdir "$dir/data/backups" "$dir/data/new" "$dir/data/new/postgres" "$dir/data/new/files"
    "$release/recovery/backup.sh" --grants "$dir/data/grants"
    compose stop api worker
    CHARLOTTE_FILES="$dir/data/files" "$release/recovery/backup.sh" "$dir/data/backups"
    compose down --timeout 60
    sed -i.old "s|^CHARLOTTE_DATA=.*|&/new|" "$release/compose/.env"
    compose up -d --wait postgres
    CHARLOTTE_FILES="$dir/data/new/files" "$release/recovery/restore.sh" "$dir"/data/backups/charlotte-* --grants "$dir/data/grants"
    compose up -d --wait
    ready
    node "$root/deploy/smoke.mjs" restored "$dir/browser"
    jobs
}

run() {
    scenario=$1
    index=$2
    dir="$state/$scenario"
    rm -rf -- "$dir"
    mkdir -p -- "$dir"/{data/postgres,data/files,data/clamav,config,package,browser}
    tar -xzf "$package" -C "$dir/package"
    release=$(echo "$dir"/package/*)
    exec 3>&1 >"$dir/run.log" 2>&1
    trap cleanup EXIT
    password=$(openssl rand -hex 24)
    SMOKE_PASSWORD=$(openssl rand -hex 16)
    export SMOKE_PASSWORD
    printf '%s\n' "$password" >"$dir/config/db-password"
    port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
    export BASE_URL="http://127.0.0.1:$port"

    scanner='"format-only"'
    extra=
    case "$scenario" in
        compose-single) profiles=single services=(charlotte) ;;
        compose-split) profiles=split services=(api worker) ;;
        compose-clamd) profiles=single,clamd services=(charlotte) scanner='{"clamd":"clamd:3310"}' ;;
        compose-versions)
            profiles=single services=(charlotte) extra="$release/compose/versions.yaml"
            mkdir "$dir/data/bundles"
            echo '[]' >"$dir/config/knowledge.json"
            ;;
        systemd-single) profiles=systemd services=(charlotte) ;;
        systemd-split) profiles=systemd services=(charlotte-api charlotte-worker@8081 charlotte-worker@8082) ;;
        *) fail "Unknown scenario: $scenario" ;;
    esac
    cat >"$dir/config/charlotte.env" <<ENV
CHARLOTTE_DATABASE_URL='postgresql://charlotte:$password@postgres:5432/charlotte?sslmode=disable'
CHARLOTTE_ADDR=0.0.0.0:8080
CHARLOTTE_ORIGIN=$BASE_URL
CHARLOTTE_ATTACHMENTS='{"store":"file","path":"/var/lib/charlotte/files","scanner":$scanner}'
ENV
    cat >"$release/compose/.env" <<ENV
COMPOSE_PROFILES=$profiles
CHARLOTTE_UID=$(id -u)
CHARLOTTE_GID=$(id -g)
CHARLOTTE_CONFIG=$dir/config
CHARLOTTE_DATA=$dir/data
CHARLOTTE_LISTEN=127.0.0.1:$port
CHARLOTTE_WORKERS=2
CHARLOTTE_BUNDLES=$dir/data/bundles
ENV
    cat >"$dir/override.yaml" <<YAML
services:
  systemd:
    build: { context: $root/deploy, dockerfile: smoke.Dockerfile }
    image: charlotte-$task-systemd
    profiles: [systemd]
    privileged: true
    cgroup: private
    networks: [database, outside]
    ports: ["127.0.0.1:$port:8080"]
    tmpfs: [/run, /tmp]
    volumes: ["$release:/package:ro", "$dir/config:/config:ro"]
YAML
    # A busy Docker host may have no free address pool left.
    if [[ -n "${CHARLOTTE_SMOKE_SUBNET:-}" ]]; then
        {
            echo "networks:"
            part=0
            for network in database scan outside; do
                echo "  $network: { ipam: { config: [{ subnet: $CHARLOTTE_SMOKE_SUBNET.$index.$part/26 }] } }"
                part=$((part + 64))
            done
        } >>"$dir/override.yaml"
    fi

    compose up -d --build --quiet-pull
    # A scan that comes before the signatures are loaded is only retried after 30 seconds.
    if [[ "$scenario" == compose-clamd ]]; then compose up -d --wait clamd; fi
    if [[ "$scenario" == systemd-* ]]; then
        for _ in {1..30}; do
            if on_host systemctl list-units >/dev/null 2>&1; then break; fi
            sleep 1
        done
        compose wait migrate || [[ "$(compose ps -a --format '{{.ExitCode}}' migrate)" == 0 ]]
        on_host /package/systemd/install.sh
        on_host runuser -u charlotte -- test -x /opt/charlotte/current/adapters/knowledge.py
        on_host systemd-analyze verify "${services[@]/%/.service}"
        on_host cp /config/charlotte.env /etc/charlotte/charlotte.env
        on_host bash -c 'chown root:root /etc/charlotte/charlotte.env && [[ $(stat -c %a /etc/charlotte/charlotte.env) == 600 ]]'
        on_host systemctl enable --now "${services[@]}"
        on_host systemctl is-active "${services[@]}"
        on_host systemd-analyze security --no-pager "${services[0]}.service" | tail -1
        if on_host runuser -u charlotte -- cat /etc/charlotte/charlotte.env >/dev/null 2>&1; then fail "The service account can read the settings"; fi
        if on_host /package/systemd/install.sh; then fail "Installed over a running service"; fi
    fi
    ready
    if [[ "$scenario" == compose-* ]]; then
        for service in "${services[@]}"; do
            compose exec -T "$service" sh -c '[ "$(id -u)" != 0 ] && grep -Eq "^[^ ]+ / [^ ]+ ro[, ]" /proc/mounts' ||
                fail "$service runs as root or on a writable root"
        done
        if [[ "$scenario" == compose-versions ]]; then
            # Without a binding, a working adapter answers that nothing is allowed.
            answer=$(compose exec -T charlotte sh -c '"$CHARLOTTE_KNOWLEDGE_ADAPTER" "$CHARLOTTE_KNOWLEDGE_CONFIG"' \
                <<<'{"tenant":"smoke","team":"t","system":"s","events":[{"service":"portal","environment":"test"}]}')
            [[ "$answer" == *'"references": []'*portal* ]] || fail "Unexpected version lookup: $answer"
        fi
        if [[ "$scenario" == compose-split ]]; then
            [[ "$(compose ps -q worker | wc -l)" -eq 2 ]] || fail "Expected two workers"
            if compose exec -T worker wget -qO- http://127.0.0.1:8080/; then fail "A worker serves the workbench"; fi
        fi
    fi

    compose exec -T postgres psql -h 127.0.0.1 -U charlotte -qv ON_ERROR_STOP=1 < <(
        printf "CREATE EXTENSION pgcrypto;\nSELECT crypt('%s', gen_salt('bf')) AS hash \\\\gset\nDROP EXTENSION pgcrypto;\n" "$SMOKE_PASSWORD"
        cat "$root/deploy/smoke.sql"
    )
    node "$root/deploy/smoke.mjs" file "$dir/browser"
    jobs

    if [[ "$scenario" == systemd-* ]]; then
        on_host systemctl stop "${services[@]}"
        for service in "${services[@]}"; do
            [[ "$(on_host systemctl show -P Result "$service")" == success ]] || fail "$service did not stop cleanly"
        done
        # A reboot must bring the enabled units back.
        on_host journalctl --no-pager >"$dir/journal-first.log"
        compose restart systemd
    else
        compose logs --no-color >"$dir/containers-first.log"
        compose down --timeout 60
        compose up -d --wait
    fi
    ready
    node "$root/deploy/smoke.mjs" trace "$dir/browser"
    jobs

    if [[ "$scenario" == compose-split ]]; then recover; fi
    if [[ "$scenario" == compose-clamd ]]; then
        compose up -d --wait clamd
        node "$root/deploy/smoke.mjs" blocked "$dir/browser"
    fi

    compose logs --no-color >"$dir/containers.log"
    if [[ "$scenario" == systemd-* ]]; then on_host journalctl --no-pager >"$dir/journal.log"; fi
    number=$(node -p 'JSON.parse(require("fs").readFileSync(process.argv[1])).number' "$dir/browser/case.json")
    grep -qh 'charlotte listening.*version=' "$dir"/*.log || fail "The version is not logged"
    if grep -lF -e "$password" -e "$SMOKE_PASSWORD" -e "$number" -e smoke-synthetic-trace "$dir"/*.log; then
        fail "A log holds private values"
    fi
}

command -v openssl >/dev/null || fail "openssl is required"
pids=()
index=0
for name in "$@"; do
    (run "$name" "$index") &
    pids+=($!)
    index=$((index + 1))
done
status=0
for pid in "${pids[@]}"; do wait "$pid" || status=1; done
exit "$status"
