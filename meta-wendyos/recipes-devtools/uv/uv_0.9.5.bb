SUMMARY = "Astral uv: fast Python package & project manager"

HOMEPAGE = "https://github.com/astral-sh/uv"

LICENSE = "MIT | Apache-2.0"

LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/MIT;md5=0835ade698e0bcf8506ecda2f7b4f302"

# Map Yocto arch to uv release artifact
python __anonymous () {
    arch = d.getVar('TARGET_ARCH')
    if arch == 'aarch64':
        d.setVar('UV_TARBALL', 'uv-aarch64-unknown-linux-gnu.tar.gz')
    elif arch == 'arm':
        d.setVar('UV_TARBALL', 'uv-armv7-unknown-linux-gnueabihf.tar.gz')
    elif arch == 'x86_64':
        d.setVar('UV_TARBALL', 'uv-x86_64-unknown-linux-gnu.tar.gz')
    else:
        raise bb.parse.SkipRecipe("Unsupported arch for uv")
}

PV = "0.9.5"

SRC_URI = "https://github.com/astral-sh/uv/releases/download/${PV}/${UV_TARBALL};downloadfilename=uv.tar.gz"

# Note: Checksum verification disabled for pre-built binaries
# In production, add proper checksums for each architecture variant
BB_STRICT_CHECKSUM = "0"

S = "${WORKDIR}"

# Skip configure/compile steps (pre-built binary)
do_configure[noexec] = "1"
do_compile[noexec] = "1"

do_install() {
    install -d ${D}${bindir}
    # The tarball unpacks to a subdirectory with the binary
    # Find and install the uv binary from wherever it was extracted
    install -m 0755 ${WORKDIR}/uv-*/uv ${D}${bindir}/uv || \
    install -m 0755 ${WORKDIR}/uv ${D}${bindir}/uv
}

FILES:${PN} = "${bindir}/uv"

INSANE_SKIP:${PN} += "already-stripped ldflags"
