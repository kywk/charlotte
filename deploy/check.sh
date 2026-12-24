#!/usr/bin/env bash
# Replay the synthetic integration suite in a fresh, isolated worktree.
set +x
set -euo pipefail
umask 077
unset CHARLOTTE_DATABASE_PASSWORD_FILE CHARLOTTE_ORIGIN CHARLOTTE_OIDC_ISSUER CHARLOTTE_OIDC_CLIENT_ID CHARLOTTE_OIDC_CLIENT_SECRET GOROOT
unset CHARLOTTE_FAULT_TENANTS CHARLOTTE_FAULT_LABELS CHARLOTTE_INSPECTIONS
unset CHARLOTTE_LOG_SITES CHARLOTTE_ANALYSIS_SITES CHARLOTTE_KNOWLEDGE_ADAPTER CHARLOTTE_KNOWLEDGE_CONFIG
unset CHARLOTTE_RECOGNITION_SITES CHARLOTTE_EMBEDDING_SITES CHARLOTTE_NOTIFY_SITES CHARLOTTE_RETENTION CHARLOTTE_ATTACHMENTS
unset CHARLOTTE_LDAP_URL CHARLOTTE_LDAP_BASE_DN CHARLOTTE_LDAP_TENANTS CHARLOTTE_LDAP_CA_FILE

fail() {
    printf 'check.sh: %s\n' "$*" >&2
    exit 1
}

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
account_dir=$(python3 -B -c 'import os, pwd; print(pwd.getpwuid(os.getuid()).pw_dir)')
account_dir=$(cd -- "$account_dir" && pwd -P)
workspace="$account_dir/workspace"
[[ "$(cd -- "$workspace" && pwd -P)" == "$workspace" &&
    "$root" == "$workspace/"* && -f "$root/.git" ]] ||
    fail "Use a fresh Git worktree inside $workspace"
cd -- "$root"
[[ ! -L .local && ! -L .local/db && ! -e .local/db/password && ! -L .local/db/password ]] ||
    fail "Existing database password or symlink; use a fresh worktree"

mkdir -p -- "$root/.local"
run_dir=$(mktemp -d "$root/.local/check.XXXXXX")
export HOME="$run_dir/home" TMPDIR="$run_dir/tmp"
export XDG_CACHE_HOME="$run_dir/cache" XDG_CONFIG_HOME="$run_dir/config"
export XDG_DATA_HOME="$run_dir/data" XDG_STATE_HOME="$run_dir/state"
export GOCACHE="$run_dir/go-cache" GOPATH="$run_dir/go" GOMODCACHE="$run_dir/go/pkg/mod"
export GOTMPDIR="$TMPDIR" GOENV=off GOTOOLCHAIN=local
export npm_config_cache="$run_dir/npm-cache" PLAYWRIGHT_BROWSERS_PATH="$run_dir/playwright"
mkdir -p -- "$HOME" "$TMPDIR" "$GOCACHE" "$GOMODCACHE" "$npm_config_cache"

go_version=$(awk '$1 == "go" { print $2 }' .tool-versions)
node_version=$(awk '$1 == "node" { print $2 }' .tool-versions)
[[ "$(go env GOVERSION)" == "go$go_version" ]] || fail "Use Go $go_version on PATH"
[[ "$(node --version)" == "v$node_version" ]] || fail "Use Node $node_version on PATH"

# Clean up even if up fails after creating the local database password.
trap 'if [[ -f .local/db/password ]]; then bash deploy/db.sh down; fi' EXIT
bash deploy/db.sh up
bash deploy/db.sh migrate
bash deploy/db.sh validate
CHARLOTTE_DATABASE_URL=$(bash deploy/db.sh url)
export CHARLOTTE_DATABASE_URL

npm ci --no-audit --no-fund --prefix web
npm run build --prefix web
export CHARLOTTE_BIN="$run_dir/charlotte"
go build -tags embedweb -o "$CHARLOTTE_BIN" ./cmd/charlotte
export PLAYWRIGHT_CHROMIUM_CHANNEL="${PLAYWRIGHT_CHROMIUM_CHANNEL:-chrome}"
export CHARLOTTE_BROWSER=1
tags=integration
if [[ "${CHARLOTTE_VERSION_REPLAY:-}" == 1 ]]; then tags=integration,knowledge; fi
go test -count=1 -tags="$tags" -v ./...
