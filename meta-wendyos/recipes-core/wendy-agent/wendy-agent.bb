SUMMARY = "WendyOS agent gRPC service"
DESCRIPTION = "Manages container applications on WendyOS and exposes a gRPC management API."
LICENSE = "Apache-2.0"
LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/Apache-2.0;md5=89aea4e17d99a7cacdbeed46a0096b10"

SRC_URI = " \
    file://wendy-agent.service \
    file://run-wendy-agent-container.sh \
"

FILESEXTRAPATHS:prepend := "${THISDIR}/${PN}:"

inherit systemd

DEPENDS += "go-native"
RDEPENDS:${PN} += "nerdctl"

SYSTEMD_SERVICE:${PN} = "wendy-agent.service"

S = "${WORKDIR}/src"

do_patch[noexec] = "1"

do_configure[noexec] = "1"

do_compile() {
    export GOARCH="${TARGET_GOARCH}"
    export GOOS="linux"
    export CGO_ENABLED=0
    export GOMODCACHE="${B}/gopath/pkg/mod"
    export GOPATH="${B}/gopath"
    mkdir -p "${GOPATH}"

    srcdir="${TOPDIR}/../../../tools/wendy-agent"
    if [ ! -d "${srcdir}" ]; then
        bbfatal "tooling directory ${srcdir} not found"
    fi

    rm -rf "${S}"
    install -d "${S}"
    cp -rT "${srcdir}" "${S}"

    apisrc="${TOPDIR}/../../../tools/api"
    if [ ! -d "${apisrc}" ]; then
        bbfatal "API module directory ${apisrc} not found"
    fi
    rm -rf "${WORKDIR}/api"
    install -d "${WORKDIR}/api"
    cp -rT "${apisrc}" "${WORKDIR}/api"

    cd "${S}"
    go build -trimpath -o "${B}/wendy-agent" .
}

do_install() {
    install -d "${D}${bindir}"
    install -m 0755 "${B}/wendy-agent" "${D}${bindir}/wendy-agent"

    install -d "${D}${libexecdir}/wendy"
    install -m 0755 "${WORKDIR}/run-wendy-agent-container.sh" "${D}${libexecdir}/wendy/run-wendy-agent-container.sh"

    install -d "${D}${systemd_system_unitdir}"
    install -m 0644 "${WORKDIR}/wendy-agent.service" "${D}${systemd_system_unitdir}/wendy-agent.service"
}

FILES:${PN} += "${libexecdir}/wendy"

SYSTEMD_AUTO_ENABLE:${PN} = "enable"
