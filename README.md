# WendyOS (Yocto-in-Docker)

Build WendyOS images for Raspberry Pi Zero 2 W, Raspberry Pi 5, and Jetson Orin Nano **inside Docker**.  
Requires only Docker on the host.

## Quick start

```bash
# 1) Build the Yocto build container
make docker

# 2) Fetch Yocto layers (poky, meta-oe, meta-raspberrypi, meta-tegra, meta-virtualization)
make layers

# 3) Build an image
make build DEVICE=pi5     # or: DEVICE=pi0w2 | DEVICE=orin-nano
```

Artifacts land in ./out and are in .gitignore.

## Flashing

### Option 1: Using the CLI tool (Recommended)

```bash
# Install the CLI tool (requires uv)
make install-cli

# Interactive installation with device selection and drive detection
wendyos os install

# Force rebuild before installing
wendyos os install --rebuild
```

The CLI tool provides:
- Interactive device selection with build status
- Real-time build log streaming (last 100 lines)
- Automatic external drive detection (USB, SD cards, NVMe)
- Progress indicators for flashing

### Option 2: Manual flashing

**Raspberry Pi** (.wic.gz is dd'able):

```bash
zcat out/wendyos-pi5.img.gz | sudo dd of=/dev/sdX bs=4M conv=fsync status=progress
```

**Jetson Orin Nano** (tegraflash bundle):

```bash
./out/flash-orin-nano.sh
# Follow prompts to enter USB recovery and flash.
```

## Defaults (customizable)

Hostname: `wendyos-device`

SSH user: `wendy`

SSH password: `wendydarling`

Services: openssh, avahi-daemon (so wendyos-device.local resolves), rsync, containerd + nerdctl, uv, Python 3.14, gRPC.

USB gadget mode is enabled only when the hardware exposes a UDC (Pi Zero 2 W micro‑USB; Pi 5 USB‑C OTG; Jetson via XUDC).

References: Raspberry Pi OTG app note (Oct 2025); forum notes on Pi 5 OTG/power; Jetson USB device mode.
