#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")"
mkfs.erofs -T 0 -U 00000000-0000-0000-0000-000000000000 ./ingressd-config.raw ./ingressd-config
