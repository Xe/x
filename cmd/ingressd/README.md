# Install ingressd on Hydaelyn

Download the raw release asset for your host architecture. The image accepts any distribution that supports systemd system extensions.

Run these commands as root. Set `asset` to the downloaded file. The installed name must match the extension name inside the image.

```sh
asset=ingressd_VERSION_amd64.raw
install -D -m 0644 "$asset" /var/lib/extensions/ingressd.raw
systemd-sysext refresh
systemctl daemon-reload
systemd-sysext status
systemctl show --property=LoadState ingressd.service
```

Check that the status lists `ingressd` and the unit reports `LoadState=loaded`.
