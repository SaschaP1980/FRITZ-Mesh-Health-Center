#!/bin/sh
# Run only on the OpenWrt target, after stopping any manual FMHC process.
# Registers but does not enable/start the service. Refuses existing service files.
set -eu
[ "$(id -u)" = 0 ] || { echo "Run as root" >&2; exit 1; }
[ "$#" = 2 ] || { echo "Usage: sh install-service.sh /mnt/MOUNT USB_UUID" >&2; exit 1; }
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
device="$(awk -v m="$mount" '$2==m && $3=="ext4" && $4 ~ /(^|,)rw(,|$)/ { print $1 }' /proc/mounts)"
[ -b "$device" ] || { echo "Expected mounted ext4 USB not found" >&2; exit 1; }
block info "$device" | awk -v u="$uuid" '
 { for(i=1;i<=NF;i++) if(tolower($i)==tolower("UUID=\"" u "\"")) ok=1 }
 END { exit !ok }' || { echo "UUID mismatch" >&2; exit 1; }
[ -f "$base/fmhc" ] && [ -x "$base/fmhc" ] && [ -f "$base/fmhc.ini" ] && [ -d "$mount/fmhc-data" ] || {
 echo "Existing fmhc-data and fmhc.ini plus executable required" >&2; exit 1;
}
for f in /etc/init.d/fmhc /etc/config/fmhc /usr/libexec/fmhc-service; do
    [ ! -e "$f" ] && [ ! -L "$f" ] || { echo "Existing service file: $f (not overwritten)" >&2; exit 1; }
done
umask 077
mkdir -p /usr/libexec
# Only small service files go to flash, not the application/data.
cp "$base/fmhc-service" /usr/libexec/fmhc-service
chmod 700 /usr/libexec/fmhc-service
cp "$base/fmhc.init" /etc/init.d/fmhc
chmod 755 /etc/init.d/fmhc
printf "config service 'main'\n\toption mount '%s'\n\toption uuid '%s'\n\toption release '%s'\n" "$mount" "$uuid" "$release" > /etc/config/fmhc
chmod 600 /etc/config/fmhc
echo "FMHC service installed (not yet enabled or started)."
echo "Use: /etc/init.d/fmhc enable ; /etc/init.d/fmhc start"
