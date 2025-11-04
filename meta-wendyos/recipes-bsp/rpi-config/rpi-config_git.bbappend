# Enable the Pi 5 PCIe lane so NVMe (and other PCIe peripherals) are usable.
# Force Gen2 to avoid link-training issues seen with several NVMe adapters.
RPI_EXTRA_CONFIG:append:raspberrypi5 = "\n\
dtparam=pciex1=on\n\
dtparam=pciex1_gen=2\n\
dtparam=pciex1_aspm=off\n\
hdmi_force_hotplug=1\n\
hdmi_drive=2\n"

# Pi 5 prefers the dedicated vc4 overlay to avoid black screen handoffs.
VC4DTBO:raspberrypi5 = "vc4-kms-v3d-pi5"
