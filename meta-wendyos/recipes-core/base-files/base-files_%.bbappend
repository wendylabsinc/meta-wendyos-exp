# Ensure /etc/hostname is set from distro var

FILESEXTRAPATHS:prepend := "${THISDIR}/files:"

python () {
    d.setVar('hostname', d.getVar('hostname') or d.getVar('MACHINE'))
}

BASEFILESISSUEINSTALL = "do_install_wendyos_issue"

do_install_wendyos_issue () {
    install -m 0644 ${WORKDIR}/issue ${D}${sysconfdir}/issue
    install -m 0644 ${WORKDIR}/issue.net ${D}${sysconfdir}/issue.net
}
