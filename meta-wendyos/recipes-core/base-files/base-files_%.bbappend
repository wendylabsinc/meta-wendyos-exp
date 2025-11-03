# Ensure /etc/hostname is set from distro var

python () {
    d.setVar('hostname', d.getVar('hostname') or d.getVar('MACHINE'))
}
