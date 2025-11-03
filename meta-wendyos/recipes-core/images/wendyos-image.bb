SUMMARY = "WendyOS base image"

LICENSE = "MIT"

inherit core-image

IMAGE_FEATURES += "ssh-server-openssh package-management"

IMAGE_INSTALL:append = " \
    iproute2 iptables \
    avahi-daemon \
    rsync \
    containerd-opencontainers nerdctl runc-opencontainers cni \
    grpc \
    python3-grpcio python3-grpcio-tools \
    uv \
    wendy-agent \
"

IMAGE_INSTALL:append:raspberrypi = " wendyos-usb-gadget"
IMAGE_INSTALL:append:tegra = " l4t-usb-device-mode"
