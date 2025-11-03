FILESEXTRAPATHS:prepend := "${THISDIR}/${PN}:"

SRC_URI:append = " file://sshd_config"

do_install:append() {
    install -d ${D}${sysconfdir}/ssh
    install -m 600 ${WORKDIR}/sshd_config ${D}${sysconfdir}/ssh/sshd_config
}

# Enable service
SYSTEMD_AUTO_ENABLE:${PN}-sshd = "enable"
