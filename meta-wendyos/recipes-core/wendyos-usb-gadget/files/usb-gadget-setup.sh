#!/usr/bin/env bash

set -euo pipefail

UDC=""
for _ in $(seq 1 10); do
  UDC=$(ls /sys/class/udc 2>/dev/null | head -n1 || true)
  [ -n "$UDC" ] && break
  sleep 1
done
[ -n "$UDC" ] || { echo "No UDC; skipping USB gadget"; exit 0; }

modprobe libcomposite || true

G=/sys/kernel/config/usb_gadget/wendy
mkdir -p $G
echo 0x1d6b > $G/idVendor   # Linux Foundation
echo 0x0104 > $G/idProduct  # Multifunction Composite
echo 0x0100 > $G/bcdDevice
echo 0x0200 > $G/bcdUSB

mkdir -p $G/strings/0x409
echo "wendyos" > $G/strings/0x409/manufacturer
echo "wendyos-device" > $G/strings/0x409/product
echo "0001" > $G/strings/0x409/serialnumber

# ECM + RNDIS (host compatibility)
mkdir -p $G/functions/ecm.usb0
mkdir -p $G/functions/rndis.usb0
mkdir -p $G/configs/c.1/strings/0x409
echo "ECM/RNDIS" > $G/configs/c.1/strings/0x409/configuration
ln -s $G/functions/ecm.usb0 $G/configs/c.1/
ln -s $G/functions/rndis.usb0 $G/configs/c.1/

echo "$UDC" > $G/UDC || true

# Bring up gadget interface if present (name varies by host)
if ip link show usb0 >/dev/null 2>&1; then
  ip addr flush dev usb0 || true
  ip addr add 10.88.0.1/24 dev usb0 || true
  ip link set dev usb0 up || true
fi
