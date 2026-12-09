curl -fsS https://hydaelyn.xeiaso.net/img/devel/version.json -o version.json
version=$(jq -er .version version.json)
qcow2="hydaelyn_$version.qcow2"
curl -fL "$(jq -er .image_url version.json)" -o "$qcow2"
curl -fL "$(jq -er .checksums_url version.json)" -o "$qcow2.SHA256SUMS"
sha256sum -c "$qcow2.SHA256SUMS"
