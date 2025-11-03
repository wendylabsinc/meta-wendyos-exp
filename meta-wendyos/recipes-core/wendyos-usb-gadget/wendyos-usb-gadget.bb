SUMMARY = "USB gadget mode (ECM/RNDIS) via ConfigFS with UDC autodetect"

LICENSE = "MIT"
LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/MIT;md5=0835ade698e0bcf8506ecda2f7b4f302"

SRC_URI = "file://enable-usb-gadget.service file://usb-gadget-setup.sh"

S = "${WORKDIR}"

inherit systemd

SYSTEMD_SERVICE:${PN} = "enable-usb-gadget.service"

RDEPENDS:${PN} = "bash"

do_install() {
    install -d ${D}${sbindir} ${D}${systemd_system_unitdir}
    install -m 0755 ${WORKDIR}/usb-gadget-setup.sh ${D}${sbindir}/usb-gadget-setup
    install -m 0644 ${WORKDIR}/enable-usb-gadget.service ${D}${systemd_system_unitdir}/
}

FILES:${PN} += "${sbindir}/usb-gadget-setup ${systemd_system_unitdir}/enable-usb-gadget.service"

SYSTEMD_AUTO_ENABLE = "enable"
