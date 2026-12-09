#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 && -f $1 ]]
asset=$(realpath "$1")
guest=$(realpath "$(dirname "$0")/ingressd-guest.sh")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
curl -fsSL https://hydaelyn.xeiaso.net/img/devel/version.json -o version.json
disk="hydaelyn_$(jq -er .version version.json).qcow2"
curl -fLsS "$(jq -er .image_url version.json)" -o "$disk"
curl -fLsS "$(jq -er .checksums_url version.json)" -o SHA256SUMS
sha256sum -c SHA256SUMS
genisoimage -quiet -R -V INGRESSD -o test.iso -graft-points "ingressd.raw=$asset" "check.sh=$guest"

cat >check.service <<'UNIT'
[Unit]
ConditionPathExists=!/etc/initrd-release
After=systemd-sysext.service
Requires=dev-disk-by\x2dlabel-INGRESSD.device
After=dev-disk-by\x2dlabel-INGRESSD.device
SuccessAction=poweroff
FailureAction=poweroff

[Service]
Type=oneshot
RuntimeDirectory=ingressd-test
ExecStart=/bin/sh -exc 'mount -o ro /dev/disk/by-label/INGRESSD /run/ingressd-test && exec /bin/sh /run/ingressd-test/check.sh'
ExecStopPost=-/usr/bin/journalctl -b -u check.service --no-pager -n 30
StandardOutput=file:/dev/ttyS1
StandardError=inherit
UNIT
# systemd-debug-generator installs the test service from firmware credentials.
printf 'io.systemd.credential.binary:systemd.extra-unit.check.service=%s' "$(base64 -w0 check.service)" >service.cred
printf 'io.systemd.credential.binary:systemd.unit-dropin.multi-user.target=%s' "$(printf '[Unit]\nWants=check.service\n' | base64 -w0)" >target.cred
cp /usr/share/OVMF/OVMF_VARS_4M.fd vars.fd
timeout 10m qemu-system-x86_64 -machine q35 -accel tcg -m 1024 -display none -nic none -monitor none -serial stdio -serial file:check.log -no-reboot \
    -drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd \
    -drive if=pflash,format=raw,file=vars.fd -drive "if=virtio,format=qcow2,file=$disk" \
    -cdrom test.iso -smbios type=11,path=service.cred -smbios type=11,path=target.cred | tee serial.log
cat check.log
grep -qxF INGRESSD_SYSEXT_PASS < <(tr -d '\r' <check.log)
