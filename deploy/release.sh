#!/usr/bin/env bash
# Build the Linux packages of one commit. The same commit gives the same files.
set -euo pipefail
umask 022

fail() {
    printf 'release.sh: %s\n' "$*" >&2
    exit 1
}

[[ $# -le 1 ]] || fail "Usage: bash deploy/release.sh [commit]"
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
cd -- "$root"
commit=$(git rev-parse --verify "${1:-HEAD}^{commit}")
version=$(git describe --tags --always --abbrev=12 "$commit")
[[ "$version" =~ ^[A-Za-z0-9._-]+$ ]] || fail "Unsupported version name: $version"
SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$commit")
export SOURCE_DATE_EPOCH

account_dir=$(python3 -B -c 'import os, pwd; print(pwd.getpwuid(os.getuid()).pw_dir)')
workspace="$(cd -- "$account_dir" && pwd -P)/workspace"
[[ -n "${CHARLOTTE_RELEASE_DIR:-}" || "$root" == "$workspace/"* ]] ||
    fail "Use a worktree inside $workspace or set CHARLOTTE_RELEASE_DIR"
out=${CHARLOTTE_RELEASE_DIR:-$root/.local/release}
mkdir -p -- "$out"
out=$(cd -- "$out" && pwd -P)
build=$(mktemp -d "$out/build.XXXXXX")
trap 'chmod -R u+w "$build"; rm -rf -- "$build"' EXIT

# Export the commit, so ignored and uncommitted files cannot reach the package.
mkdir "$build/src"
git archive "$commit" | tar -x -C "$build/src"
cd -- "$build/src"
export GOENV=off GOFLAGS= GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux GOAMD64=v1 GOARM64=v8.0
export GOCACHE="${GOCACHE:-$out/cache/go-build}" GOPATH="${GOPATH:-$out/cache/go}" npm_config_cache="${npm_config_cache:-$out/cache/npm}"
unset GOROOT
[[ "$(go env GOVERSION)" == "go$(awk '$1 == "go" { print $2 }' .tool-versions)" ]] || fail "Use the Go version in .tool-versions"
[[ "$(node --version)" == "v$(awk '$1 == "node" { print $2 }' .tool-versions)" ]] || fail "Use the Node version in .tool-versions"
source deploy/versions.sh
for image in "$POSTGRES_IMAGE" "$FLYWAY_IMAGE" "$RUNTIME_IMAGE" "$PYTHON_IMAGE" "$CLAMAV_IMAGE"; do
    grep -qrF -- "$image" deploy/compose || fail "deploy/compose does not use $image"
done

[[ -n "${RAGGLE_CHECKOUT:-}" ]] || fail "Set RAGGLE_CHECKOUT to a Raggle repository"
git -C "$RAGGLE_CHECKOUT" archive "$RAGGLE_COMMIT" raggle | tar -x -C adapters

npm ci --no-audit --no-fund --silent --prefix web
npm run build --silent --prefix web >&2
packages=()
builds=()
for arch in amd64 arm64; do
    name="charlotte-$version-linux-$arch"
    package="$build/$name"
    mkdir -p "$package/db" "$package/adapters" "$package/recovery"
    # The time zones are built in, because calendars and log sources need them.
    GOARCH=$arch go build -trimpath -buildvcs=false -tags embedweb,timetzdata \
        -ldflags "-s -w -buildid= -X main.version=$version" -o "$package/charlotte" ./cmd/charlotte &
    builds+=($!)
    cp -R db/migration "$package/db/"
    cp -R adapters/knowledge.py adapters/ci_bundle.py adapters/requirements.txt adapters/raggle "$package/adapters/"
    printf '%s\n' "$version" >"$package/VERSION"
    cp LICENSE NOTICE "$package/"
    cp deploy/backup.sh deploy/restore.sh deploy/restore.sql "$package/recovery/"
    cp -R deploy/systemd deploy/compose deploy/charlotte.env.example "$package/"
    for file in compose.yaml versions.yaml; do
        sed "s/CHARLOTTE_VERSION:-local/CHARLOTTE_VERSION:-$version/" "deploy/compose/$file" >"$package/compose/$file"
    done
    packages+=("$name")
done
for pid in "${builds[@]}"; do wait "$pid"; done

python3 -B - "$build" "$out" "${packages[@]}" <<'PY'
import gzip, hashlib, os, pathlib, sys, tarfile

build, out, *names = sys.argv[1:]
epoch = int(os.environ["SOURCE_DATE_EPOCH"])

def fixed(entry):
    entry.uid = entry.gid = 0
    entry.uname = entry.gname = "root"
    entry.mtime = epoch
    entry.mode = 0o755 if entry.isdir() or entry.name.endswith(("/charlotte", "/knowledge.py", ".sh")) else 0o644
    return entry

sums = []
for name in names:
    package = pathlib.Path(build, name)
    target = pathlib.Path(out, name + ".tar.gz")
    with open(target, "wb") as raw, gzip.GzipFile("", "wb", 9, raw, epoch) as packed:
        with tarfile.open(fileobj=packed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
            for path in [package, *sorted(package.rglob("*"))]:
                tar.add(path, str(path.relative_to(build)), recursive=False, filter=fixed)
    sums.append(f"{hashlib.sha256(target.read_bytes()).hexdigest()}  {target.name}\n")
pathlib.Path(out, "SHA256SUMS").write_text("".join(sums))
PY
cat "$out/SHA256SUMS"
