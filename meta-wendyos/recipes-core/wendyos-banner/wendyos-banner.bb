SUMMARY = "WendyOS console banner"

LICENSE = "MIT"
LIC_FILES_CHKSUM = "file://${COMMON_LICENSE_DIR}/MIT;md5=0835ade698e0bcf8506ecda2f7b4f302"

SRC_URI = "file://logo-ascii-art.txt"

S = "${WORKDIR}"

do_install() {
    install -d ${D}${sysconfdir}
    install -m 0644 ${WORKDIR}/logo-ascii-art.txt ${D}${sysconfdir}/issue
    install -m 0644 ${WORKDIR}/logo-ascii-art.txt ${D}${sysconfdir}/motd
}

FILES:${PN} += "${sysconfdir}/issue ${sysconfdir}/motd"
