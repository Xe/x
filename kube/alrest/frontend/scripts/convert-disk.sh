version=v2026.12.09.1737
qcow2="./hydaelyn_$version.qcow2"

raw="hydaelyn_$version.raw"

qemu-img convert -f qcow2 -O raw "$qcow2" "$raw"
qemu-img info "$raw"

export AWS_PROFILE=tigris

aws s3 cp "./${raw}" "s3://xedn/dl/hydaelyn/${raw}"
image_url="https://files.xeiaso.net/dl/hydaelyn/${raw}"

vultr-cli snapshot create-url --url "$image_url" \
	--description "Hydaelyn $version" --uefi
