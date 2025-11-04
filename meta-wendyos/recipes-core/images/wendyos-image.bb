SUMMARY = "WendyOS base image"

LICENSE = "MIT"

inherit core-image extrausers

IMAGE_FEATURES += "ssh-server-openssh package-management"

IMAGE_INSTALL:append = " \
    iproute2 iptables \
    avahi-daemon avahi-ssh-service \
    dnsmasq \
    dbus \
    libnss-mdns \
    rsync \
    containerd-opencontainers nerdctl runc-opencontainers cni \
    grpc \
    python3-grpcio python3-grpcio-tools \
    uv \
    wendyos-banner \
    wendy-agent \
    wendyos-firstboot \
"

IMAGE_INSTALL:append:raspberrypi = " wendyos-usb-gadget"
IMAGE_INSTALL:append:tegra = " l4t-usb-device-mode"

# Create the default Wendy developer account with a preset password hash.
EXTRA_USERS_PARAMS += "\
    useradd -p '${WENDY_SSH_PASS_HASH}' -G wheel,dialout,video,users ${WENDY_SSH_USER}; \
"
