#!/bin/sh
# Run only on the OpenWrt target, after stopping any manual FMHC process.
# Registers but does not enable/start the service. Refuses existing files unless explicit disabled-service upgrade.
set -eu
[ "$(id -u)" = 0 ] || { echo "Run as root" >&2; exit 1; }
[ "$#" = 2 ] || { [ "$#" = 3 ] && [ "$3" = "--upgrade" ]; } || { echo "Usage: sh install-service.sh /mnt/MOUNT USB_UUID [--upgrade]" >&2; exit 1; }
upgrade=${3:-}
for tool in id dirname basename awk block uci readlink sleep pidof cp chmod mkdir mv; do
    command -v "$tool" >/dev/null || { echo "Missing command: $tool" >&2; exit 1; }
done
mount=$1
uuid=$2
base="$(cd "$(dirname "$0")" && pwd -P)"
release="$(basename "$base")"
case "$mount" in /mnt/*) ;; *) exit 1;; esac
case "$mount" in *[!a-zA-Z0-9_./-]*|*/../*|*/./*|*/|*/..|*/.) exit 1;; esac
case "$uuid" in ''|*[!a-fA-F0-9-]*) exit 1;; esac
case "$release" in ''|.|..|*[!a-zA-Z0-9_.-]*) exit 1;; esac
[ "$base" = "$mount/$release" ] || exit 1
[ -f /etc/rc.common ] && command -v block >/dev/null && command -v uci >/dev/null || exit 1
# Reuse the production guard in read-only check mode before flash writes.
sh "$base/fmhc-service" "$mount" "$uuid" "$release" --check
if pidof fmhc >/dev/null; then
    echo "FMHC still running; stop the old instance first" >&2
    exit 1
fi
if [ "$upgrade" = "--upgrade" ]; then
    [ -f /etc/init.d/fmhc ] && [ -f /etc/config/fmhc ] && [ -f /usr/libexec/fmhc-service ] || exit 1
    if /etc/init.d/fmhc enabled; then
        echo "Disable old FMHC service before upgrade" >&2; exit 1
    fi
    old_mount="$(uci get fmhc.main.mount)" || exit 1
    old_uuid="$(uci get fmhc.main.uuid)" || exit 1
    old_release="$(uci get fmhc.main.release)" || exit 1
    [ "$old_mount" = "$mount" ] && [ "$old_uuid" = "$uuid" ] && [ -n "$old_release" ] && [ "$old_release" != "$release" ] || exit 1
    # Backup small previous service files to the verified USB release.
    umask 077
    mkdir "$base/service-backup"
    cp /etc/init.d/fmhc "$base/service-backup/fmhc.init"
    cp /usr/libexec/fmhc-service "$base/service-backup/fmhc-service"
    cp /etc/config/fmhc "$base/service-backup/fmhc.config"
else
    for f in /etc/init.d/fmhc /etc/config/fmhc /usr/libexec/fmhc-service; do
        [ ! -e "$f" ] && [ ! -L "$f" ] || { echo "Existing service file: $f (not overwritten)" >&2; exit 1; }
    done
fi
umask 077
for f in /etc/init.d/fmhc.new /etc/config/fmhc.new /usr/libexec/fmhc-service.new; do
    [ ! -e "$f" ] && [ ! -L "$f" ] || { echo "Existing temporary path: $f" >&2; exit 1; }
done
mkdir -p /usr/libexec
# Only small service files go to flash, not the application/data.
cp "$base/fmhc-service" /usr/libexec/fmhc-service.new
chmod 700 /usr/libexec/fmhc-service.new
cp "$base/fmhc.init" /etc/init.d/fmhc.new
chmod 755 /etc/init.d/fmhc.new
mv /usr/libexec/fmhc-service.new /usr/libexec/fmhc-service
mv /etc/init.d/fmhc.new /etc/init.d/fmhc
printf "config service 'main'\n\toption mount '%s'\n\toption uuid '%s'\n\toption release '%s'\n" "$mount" "$uuid" "$release" > /etc/config/fmhc.new
chmod 600 /etc/config/fmhc.new
mv /etc/config/fmhc.new /etc/config/fmhc
echo "FMHC service installed (not yet enabled or started)."
echo "Use: /etc/init.d/fmhc enable ; /etc/init.d/fmhc start"
