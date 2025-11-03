#!/usr/bin/env bash

set -euo pipefail

source "$(dirname "$0")/_common.sh"

# Pass host UID/GID to Docker build to avoid permission issues
docker build -t "$DOCKER_TAG" \
  --build-arg USER_UID=$(id -u) \
  --build-arg USER_GID=$(id -g) \
  -f docker/Dockerfile .

echo "Docker image ready: $DOCKER_TAG"
