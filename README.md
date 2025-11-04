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

### Option 1: Using the Wendy Go CLI (Recommended)

```bash
# Run directly from the repo (requires Go 1.21+)
go run ./tools/wendy os install

# Force rebuild before installing
go run ./tools/wendy os install --rebuild

# Non-interactive example (prebuilt image + known disk)
go run ./tools/wendy os install \
  --device pi5 --hostname lab-console \
  --image ./out/wendyos-pi5.img.gz --disk /dev/sdX
```

During flashing on macOS/Linux the CLI requests `sudo` so `dd` can write raw blocks. Windows flashing is not supported because the workflow relies on Unix utilities.
When run interactively, the installer prompts for a hostname (defaulting to `wendyos-<device>`); supply `--hostname` to skip the prompt. The selected name is dropped onto the device’s boot partition and applied automatically on first boot, so cached images can be reused without a rebuild.

Supporting commands:

```bash
go run ./tools/wendy devices        # discover hosts via Avahi
go run ./tools/wendy disks list     # removable disks
go run ./tools/wendy disks list --all  # include internal disks
```

The CLI tool provides:
- Interactive device selection with build status
- Hostname prompt with sane defaults (e.g. `wendyos-pi5`) and validation
- First-boot hostname staging (no rebuild required to change the device name)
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

## Developer tooling

The Go workspace rooted at `go.work` references three modules under `tools/`:

- `wendy`: the Bubble Tea-powered desktop CLI.
- `wendy-agent`: the gRPC service that runs on WendyOS and manages application containers via nerdctl.

Build both binaries:

```bash
go work sync               # optional after checkout
go build ./tools/wendy/...
go build ./tools/wendy-agent/...
```

From the repository root you can invoke the CLI without installing:

```bash
go run ./tools/wendy help
go run ./tools/wendy devices          # discover hosts via Avahi
go run ./tools/wendy disks list       # list removable drives on the host
go run ./tools/wendy apps list --agent wendyos-device.local:7443
```

The agent is baked into the Yocto image via the `wendy-agent` recipe; it launches inside a privileged container at boot and exposes gRPC on port `7443`.

## Defaults (customizable)

Hostname: `wendyos-device` (Yocto default; the installer suggests `wendyos-<device>` but you can override)

SSH user: `wendy`

SSH password: `wendydarling`

Services: openssh, avahi-daemon (so wendyos-device.local resolves), rsync, containerd + nerdctl, uv, wendy-agent (gRPC), wendy-apply-hostname (first boot), usb gadget (where hardware supports a UDC).

USB gadget mode is enabled only when the hardware exposes a UDC (Pi Zero 2 W micro‑USB; Pi 5 USB‑C OTG; Jetson via XUDC).

References: Raspberry Pi OTG app note (Oct 2025); forum notes on Pi 5 OTG/power; Jetson USB device mode.
