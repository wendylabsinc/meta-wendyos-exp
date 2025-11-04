CMDLINE_ROOT_PARTITION = "LABEL=root"

# Prefer the NVMe root device on Pi 5, with a short delay for link training.
CMDLINE_ROOT_PARTITION:raspberrypi5 = "/dev/nvme0n1p2"
CMDLINE_EXTRA:raspberrypi5 = " rootdelay=5"

# Always keep a local console so HDMI shows kernel/sysinit logs.
CMDLINE:append = " console=tty1${CMDLINE_EXTRA}"
