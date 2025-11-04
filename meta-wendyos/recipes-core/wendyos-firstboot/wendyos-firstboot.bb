SUMMARY = "First-boot helpers for WendyOS"
DESCRIPTION = "Applies hostname customization dropped onto the boot partition before first boot."
LICENSE = "MIT"
LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/MIT;md5=0835ade698e0bcf8506ecda2f7b4f302"

SRC_URI = "file://apply-hostname.sh file://wendy-apply-hostname.service"

S = "${WORKDIR}"

inherit systemd

SYSTEMD_SERVICE:${PN} = "wendy-apply-hostname.service"
SYSTEMD_AUTO_ENABLE:${PN} = "enable"

do_install() {
    install -d ${D}${libexecdir}/wendy
    install -m 0755 ${WORKDIR}/apply-hostname.sh ${D}${libexecdir}/wendy/apply-hostname.sh

    install -d ${D}${systemd_system_unitdir}
    install -m 0644 ${WORKDIR}/wendy-apply-hostname.service ${D}${systemd_system_unitdir}/wendy-apply-hostname.service
}

FILES:${PN} += "${libexecdir}/wendy ${systemd_system_unitdir}/wendy-apply-hostname.service"
