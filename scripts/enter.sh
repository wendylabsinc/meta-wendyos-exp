#!/usr/bin/env bash

set -euo pipefail

source "$(dirname "$0")/_common.sh"

docker run --rm -it \
  -v "$(pwd)":/work \
  -v "$DL_DIR":"$DL_DIR" -v "$SSTATE_DIR":"$SSTATE_DIR" \
  -e DL_DIR="$DL_DIR" -e SSTATE_DIR="$SSTATE_DIR" \
  "$DOCKER_TAG" bash
