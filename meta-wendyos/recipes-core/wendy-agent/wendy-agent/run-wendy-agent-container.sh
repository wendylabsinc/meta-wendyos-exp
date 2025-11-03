#!/bin/sh
set -eu

IMAGE="${WENDY_AGENT_IMAGE:-docker.io/library/alpine:3.20}"
NERDCTL="${WENDY_AGENT_NERDCTL:-nerdctl}"
NAME="wendy-agent"

mkdir -p /var/lib/wendy-agent || true

if ! command -v "${NERDCTL}" >/dev/null 2>&1; then
    echo "nerdctl not found" >&2
    exit 1
fi

# Pre-pull the base image if possible (ignore errors to allow offline usage)
"${NERDCTL}" pull "${IMAGE}" >/dev/null 2>&1 || true

# Remove any previous container
"${NERDCTL}" rm -f "${NAME}" >/dev/null 2>&1 || true

exec "${NERDCTL}" run -d \
    --name "${NAME}" \
    --restart unless-stopped \
    --network host \
    --pid host \
    --privileged \
    -v /usr/bin/wendy-agent:/usr/local/bin/wendy-agent:ro \
    -v /var/lib/wendy-agent:/var/lib/wendy-agent \
    "${IMAGE}" /usr/local/bin/wendy-agent
