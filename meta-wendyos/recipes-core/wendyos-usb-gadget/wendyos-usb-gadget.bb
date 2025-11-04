SUMMARY = "USB gadget mode (ECM/RNDIS) via ConfigFS with UDC autodetect"

LICENSE = "MIT"
LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/MIT;md5=0835ade698e0bcf8506ecda2f7b4f302"

SRC_URI = "file://enable-usb-gadget.service \
           file://usb-gadget-dhcp.service \
           file://usb-gadget-setup.sh \
           file://dnsmasq-usb.conf \
"

S = "${WORKDIR}"

inherit systemd

SYSTEMD_SERVICE:${PN} = "enable-usb-gadget.service usb-gadget-dhcp.service"

RDEPENDS:${PN} = "bash dnsmasq"

do_install() {
    install -d ${D}${sbindir} ${D}${systemd_system_unitdir} ${D}${sysconfdir}/dnsmasq.d
    install -m 0755 ${WORKDIR}/usb-gadget-setup.sh ${D}${sbindir}/usb-gadget-setup
    install -m 0644 ${WORKDIR}/enable-usb-gadget.service ${D}${systemd_system_unitdir}/
    install -m 0644 ${WORKDIR}/usb-gadget-dhcp.service ${D}${systemd_system_unitdir}/
    install -m 0644 ${WORKDIR}/dnsmasq-usb.conf ${D}${sysconfdir}/dnsmasq.d/wendy-usb.conf
}

FILES:${PN} += " \
    ${sbindir}/usb-gadget-setup \
    ${systemd_system_unitdir}/enable-usb-gadget.service \
    ${systemd_system_unitdir}/usb-gadget-dhcp.service \
    ${sysconfdir}/dnsmasq.d/wendy-usb.conf \
"

SYSTEMD_AUTO_ENABLE = "enable"
