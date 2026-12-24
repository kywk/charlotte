#!/usr/bin/env bash
# Install this package on a systemd host. Run it again from an older package to go back.
set -euo pipefail
umask 022

fail() {
    printf 'install.sh: %s\n' "$*" >&2
    exit 1
}

[[ $EUID == 0 ]] || fail "Run as root"
package=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
version=$("$package/charlotte" version | awk '{ print $2 }')
[[ "$version" =~ ^[A-Za-z0-9._-]+$ ]] || fail "Cannot read the package version"
running=$(systemctl list-units --plain --no-legend --state=active,activating,deactivating 'charlotte*.service' | awk '{ print $1 }')
[[ -z "$running" ]] || fail "Stop these first: ${running//$'\n'/ }"

target="/opt/charlotte/releases/$version"
if [[ "$package" != "$target" ]]; then
    install -d /opt/charlotte/releases
    rm -rf -- "$target.new"
    cp -R -- "$package" "$target.new"
    chown -R root:root "$target.new"
    # A strict umask while unpacking would leave the service unable to run it.
    chmod -R u=rwX,go=rX "$target.new"
    rm -rf -- "$target"
    mv -- "$target.new" "$target"
fi
install -D -m 0644 "$target/systemd/charlotte.sysusers.conf" /etc/sysusers.d/charlotte.conf
systemd-sysusers /etc/sysusers.d/charlotte.conf
install -d -m 0755 /etc/charlotte
[[ -e /etc/charlotte/charlotte.env ]] ||
    install -m 0600 "$target/charlotte.env.example" /etc/charlotte/charlotte.env
install -m 0644 "$target"/systemd/*.service /etc/systemd/system/
ln -sfn "releases/$version" /opt/charlotte/current
systemctl daemon-reload
printf 'Installed %s. Edit /etc/charlotte/charlotte.env, migrate the database, then enable the services.\n' "$version"
