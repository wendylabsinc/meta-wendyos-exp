FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    gawk wget git-core diffstat unzip texinfo build-essential chrpath socat cpio \
    python3 python3-pip python3-pexpect xz-utils debianutils iputils-ping file bc \
    coreutils bmap-tools locales zstd rsync curl ca-certificates sudo liblz4-tool \
    libssl-dev libncurses5-dev \
 && rm -rf /var/lib/apt/lists/*

# Ensure UTF-8 locale required by Yocto tooling
RUN sed -i 's/# en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
 && locale-gen en_US.UTF-8 \
 && update-locale LANG=en_US.UTF-8
ENV LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8

# Optional: kas is handy, but scripts here don't require it

# Build user - use host UID/GID to avoid permission issues with mounted volumes
ARG USER_UID=1000
ARG USER_GID=1000
RUN groupadd -g ${USER_GID} builder 2>/dev/null || true \
 && useradd -u ${USER_UID} -g ${USER_GID} -ms /bin/bash builder \
 && mkdir -p /etc/sudoers.d \
 && echo 'builder ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/builder \
 && chmod 0440 /etc/sudoers.d/builder
USER builder
WORKDIR /work
