#!/usr/bin/env bash
set -euo pipefail

source "$(dirname "$0")/_common.sh"

DEVICE=${DEVICE:-}

[ -n "$DEVICE" ] || { echo "Usage: DEVICE=pi0w2|pi5|orin-nano $0"; exit 2; }

MACHINE=$(machine_for_device "$DEVICE")
BUILD_TOP="$BUILD_DIR/$MACHINE"
CONF_DIR="$BUILD_TOP/conf"

# Defaults (customize via configs/defaults.env or env vars)
source configs/defaults.env

# Prepare build dir with conf
mkdir -p "$CONF_DIR"

# bblayers.conf
cat >"$CONF_DIR/bblayers.conf" <<'EOF'
LCONF_VERSION = "7"

BBPATH = "${TOPDIR}"

BBLAYERS ?= " \
  ${TOPDIR}/../../layers/poky/meta \
  ${TOPDIR}/../../layers/poky/meta-poky \
  ${TOPDIR}/../../layers/poky/meta-yocto-bsp \
  ${TOPDIR}/../../layers/meta-openembedded/meta-oe \
  ${TOPDIR}/../../layers/meta-openembedded/meta-filesystems \
  ${TOPDIR}/../../layers/meta-openembedded/meta-networking \
  ${TOPDIR}/../../layers/meta-openembedded/meta-python \
  ${TOPDIR}/../../layers/meta-virtualization \
  ${TOPDIR}/../../layers/meta-raspberrypi \
  ${TOPDIR}/../../layers/meta-tegra \
  ${TOPDIR}/../../../meta-wendyos \
"
EOF

# local.conf
# Convert host paths to container paths (everything is under /work in container)
CONTAINER_DL_DIR="/work/yocto/downloads"
CONTAINER_SSTATE_DIR="/work/yocto/sstate-cache"

cat >"$CONF_DIR/local.conf" <<EOF
CONF_VERSION = "2"

MACHINE = "$MACHINE"

DISTRO ?= "wendyos"

DL_DIR ?= "$CONTAINER_DL_DIR"

SSTATE_DIR ?= "$CONTAINER_SSTATE_DIR"

PACKAGE_CLASSES ?= "package_deb"

EXTRA_IMAGE_FEATURES ?= "ssh-server-openssh"

INIT_MANAGER = "systemd"

DISTRO_FEATURES:append = " systemd virtualization"

# default hostname/user (override via env)
WENDY_HOSTNAME ?= "${WENDY_HOSTNAME:-wendyos-device}"
WENDY_SSH_USER ?= "${WENDY_SSH_USER:-wendy}"
WENDY_SSH_PASS_HASH ?= "${WENDY_SSH_PASS_HASH:-\$6\$Jt2a5xtbB3x3W8u6\$Tl.GuLpPzxPGpnvJ6lhEE8BKIuNqcpqFoa113p8rJqspIzbYm93autrpeoaulO1QAt3CBQ1UosYcRtNqy.9ge0}"

# Raspberry Pi boot customizations (only used by rpi machines)
RPI_EXTRA_CONFIG:append = "\\n# WendyOS USB gadget\\n dtoverlay=dwc2,dr_mode=peripheral"
# rpi-cmdline recipe composes cmdline; append modules
CMDLINE:append = " modules-load=dwc2"

# Avoid macOS case-insensitive host FS by placing TMPDIR inside container FS
TMPDIR = "/opt/build/tmp-${MACHINE}"

EOF

# Device-specific tweaks
case "$DEVICE" in
  pi0w2|pi5)
    # okay — wic image will be dd'able
    cat >> "$CONF_DIR/local.conf" <<'EOF'
IMAGE_FSTYPES += " wic.gz wic.bmap"
WKS_FILE ?= "rpi-sdcard.wks"
EOF
    ;;
  orin-nano)
    # meta-tegra standard tegraflash pack; helper script wraps it
    cat >> "$CONF_DIR/local.conf" <<'EOF'
IMAGE_CLASSES:append = " image_types_tegra"
IMAGE_FSTYPES = "tegraflash"
EOF
    ;;
esac

# Check if Docker image exists
if ! docker image inspect "$DOCKER_TAG" &>/dev/null; then
    echo "Error: Docker image '$DOCKER_TAG' not found."
    echo "Please build it first with: make docker"
    exit 1
fi

# Run bitbake inside Docker as non-root (BitBake forbids root)
# Detect if we're in an interactive terminal
if [ -t 0 ]; then
  DOCKER_FLAGS="-it"
else
  DOCKER_FLAGS="-t"
fi

docker run --rm $DOCKER_FLAGS \
  -v "$(pwd)":/work \
  -w /work/yocto/build/$MACHINE \
  -e DL_DIR="$DL_DIR" -e SSTATE_DIR="$SSTATE_DIR" \
  "$DOCKER_TAG" bash -lc "
    sudo mkdir -p /opt/build && sudo chown -R \$(id -u):\$(id -g) /opt/build && \
    source ../../layers/poky/oe-init-build-env . && \
    bitbake wendyos-image && \
    mkdir -p /work/out && \
    for deploy_dir in /opt/build/tmp-$MACHINE*/deploy/images/$MACHINE; do \
      [ -d "\$deploy_dir" ] || continue; \
      cp -v "\$deploy_dir"/*.wic* /work/out/ 2>/dev/null || true; \
      cp -v "\$deploy_dir"/*.bmap /work/out/ 2>/dev/null || true; \
      cp -v "\$deploy_dir"/*.tegraflash.tar.gz /work/out/ 2>/dev/null || true; \
    done
  "

# Collect/rename artifacts in ./out on host
mkdir -p "$OUT_DIR"
if [[ "$DEVICE" == pi0w2 || "$DEVICE" == pi5 ]]; then
  shopt -s nullglob
  artifacts=("$OUT_DIR"/wendyos-image-$MACHINE*.wic*)
  shopt -u nullglob
  if (( ${#artifacts[@]} )); then
    IMG="${artifacts[0]}"
    cp -v "$IMG" "$OUT_DIR/wendyos-$DEVICE.img.gz"
    cp -v "$OUT_DIR"/*.bmap "$OUT_DIR/" 2>/dev/null || true
    echo "dd example: zcat out/wendyos-$DEVICE.img.gz | sudo dd of=/dev/sdX bs=4M conv=fsync status=progress"
  else
    echo "No .wic artifact found in $OUT_DIR yet; see build logs above."
  fi
else
  PKG=$(ls "$OUT_DIR"/wendyos-image-$MACHINE*.tegraflash.tar.gz 2>/dev/null | head -n1)
  if [[ -n "$PKG" ]]; then
    cp scripts/flash-jetson.sh "$OUT_DIR/flash-$DEVICE.sh"
    chmod +x "$OUT_DIR/flash-$DEVICE.sh"
    echo "Jetson bundle ready: $OUT_DIR/$(basename "$PKG") (use out/flash-$DEVICE.sh)"
  else
    echo "No Jetson tegraflash bundle found in $OUT_DIR yet; see build logs above."
  fi
fi
