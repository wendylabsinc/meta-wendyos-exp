#!/usr/bin/env bash

set -euo pipefail

source "$(dirname "$0")/_common.sh"

cd "$LAYERS_DIR"

fetch() {
  local name="$1" url="$2" branch="$3"
  if [ ! -d "$name" ]; then
    git clone --branch "$branch" --depth 1 "$url" "$name"
  else
    (cd "$name" && git fetch origin "$branch" && git checkout "$branch" && git pull --ff-only)
  fi
}

# Core Yocto + layers (scarthgap LTS)
fetch poky                   https://git.yoctoproject.org/poky scarthgap
fetch meta-openembedded      https://github.com/openembedded/meta-openembedded scarthgap
fetch meta-raspberrypi       https://github.com/agherzan/meta-raspberrypi scarthgap
fetch meta-virtualization    https://git.yoctoproject.org/meta-virtualization scarthgap
fetch meta-tegra             https://github.com/OE4T/meta-tegra scarthgap

echo "Layers ready under $LAYERS_DIR"

# Pin shared DL/SSTATE for faster rebuilds
mkdir -p "$DL_DIR" "$SSTATE_DIR"
