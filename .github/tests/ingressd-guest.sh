#!/bin/sh
set -eux
export SYSTEMD_LOG_TARGET=console SYSTEMD_COLORS=0 SYSTEMD_PAGER=cat
. /usr/lib/os-release
test "$ID" = hydaelyn
test ! -e /usr/bin/ingressd
sha256sum /usr/lib/os-release > /run/host-os.sha256
install -D -m 0644 /run/ingressd-test/ingressd.raw /var/lib/extensions/ingressd.raw
systemd-sysext refresh
systemctl daemon-reload
systemd-sysext status --no-pager --no-legend | grep -w ingressd
grep -Fx ID=_any /usr/lib/extension-release.d/extension-release.ingressd
test -x /usr/bin/ingressd
test "$(systemctl show --value -p LoadState ingressd.service)" = loaded
test "$(systemctl show --value -p FragmentPath ingressd.service)" = /usr/lib/systemd/system/ingressd.service
sha256sum -c /run/host-os.sha256
echo INGRESSD_SYSEXT_PASS
