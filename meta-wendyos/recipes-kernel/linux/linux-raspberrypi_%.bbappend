FILESEXTRAPATHS:prepend := "${THISDIR}/${PN}:"

SRC_URI += "file://cfg/nvme.cfg"

# Build NVMe support into the kernel so Pi 5 can boot directly from NVMe.
KERNEL_FEATURES:append:raspberrypi = " cfg/nvme.cfg"
