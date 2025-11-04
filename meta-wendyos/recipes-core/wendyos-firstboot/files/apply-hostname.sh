#!/usr/bin/env sh

set -eu

MARKER_FILE=""

for marker in /boot/wendy/hostname.txt /boot/firmware/wendy/hostname.txt; do
    if [ -f "${marker}" ]; then
        MARKER_FILE="${marker}"
        break
    fi
done

if [ -z "${MARKER_FILE:-}" ]; then
    exit 0
fi

hostname="$(tr -d '\r\n\t ' < "${MARKER_FILE}")"

if [ -z "${hostname}" ]; then
    rm -f "${MARKER_FILE}"
    exit 0
fi

if ! hostnamectl set-hostname "${hostname}"; then
    echo "failed to set hostname to ${hostname}" >&2
    exit 1
fi

systemctl restart avahi-daemon >/dev/null 2>&1 || true

rm -f "${MARKER_FILE}"
sync || true
