#!/usr/bin/env bash

set -euo pipefail

# Shared vars
export DOCKER_TAG=${DOCKER_TAG:-wendyos-yocto:scarthgap}

export YOCTO_DIR=${YOCTO_DIR:-$(pwd)/yocto}

export LAYERS_DIR="$YOCTO_DIR/layers"

export BUILD_DIR="$YOCTO_DIR/build"

export DL_DIR=${DL_DIR:-$YOCTO_DIR/downloads}

export SSTATE_DIR=${SSTATE_DIR:-$YOCTO_DIR/sstate-cache}

export OUT_DIR=${OUT_DIR:-$(pwd)/out}

mkdir -p "$LAYERS_DIR" "$BUILD_DIR" "$DL_DIR" "$SSTATE_DIR" "$OUT_DIR"

# Map friendly DEVICE → MACHINE
machine_for_device() {
  case "${1:-}" in
    pi0w2)      echo "raspberrypi0-2w-64" ;;
    pi5)        echo "raspberrypi5" ;;
    orin-nano)  echo "jetson-orin-nano-devkit" ;; # devkit MACHINE in meta-tegra
    *) echo "Unknown DEVICE: $1" >&2; exit 2;;
  esac
}
