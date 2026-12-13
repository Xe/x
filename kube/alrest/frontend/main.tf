terraform {
  required_providers {
    tailscale = {
      source  = "tailscale/tailscale"
      version = "~> 0.30"
    }
    vultr = {
      source  = "vultr/vultr"
      version = "~> 2.21"
    }
  }
}

provider "vultr" {}

data "vultr_snapshot" "hydaelyn" {
  filter {
    name   = "id"
    values = ["c5dd47bb-f1f3-4b8c-9ae4-4ec35140476c"] # Hydaelyn v2026.12.09.1737
  }
}

resource "tailscale_tailnet_key" "enrollment" {
  reusable      = true
  ephemeral     = false
  preauthorized = true
  expiry        = 3600 # Expiration in seconds (e.g., 1 hour)
  description   = "ingressd node authkey"
  tags          = ["tag:vm"]
}

resource "vultr_instance" "vidraal" {
  region      = "yto"
  plan        = "vc2-1c-1gb"
  snapshot_id = data.vultr_snapshot.hydaelyn.id
  label       = "vidraal"
  hostname    = "vidraal"
  enable_ipv6 = true
  tags        = ["ingressd", "alrest"]

  user_data = file("./nodes/vidraal.yaml")
}

resource "vultr_instance" "xaela" {
  region      = "yto"
  plan        = "vc2-1c-1gb"
  snapshot_id = data.vultr_snapshot.hydaelyn.id
  label       = "xaela"
  hostname    = "xaela"
  enable_ipv6 = true
  tags        = ["ingressd", "alrest"]

  user_data = file("./nodes/xaela.yaml")
}

locals {
  ingressd_confext = "${path.module}/confexts/ingressd-config.raw"
  ingressd_url     = "https://github.com/Xe/x/releases/download/v1.32.0/ingressd_1.32.0_amd64.raw"
}

resource "terraform_data" "ingressd" {
  for_each = {
    vidraal = vultr_instance.vidraal
    xaela   = vultr_instance.xaela
  }

  triggers_replace = [
    each.value.id,
    filesha256(local.ingressd_confext),
    local.ingressd_url,
    tailscale_tailnet_key.enrollment.id,
  ]

  connection {
    type    = "ssh"
    host    = each.value.main_ip
    user    = "xe"
    agent   = true
    timeout = "10m"
  }

  provisioner "file" {
    source      = local.ingressd_confext
    destination = "ingressd-config.raw"
  }

  provisioner "remote-exec" {
    inline = [<<-SH
      set -eu
      image=$(mktemp)
      trap 'rm -f "$image"' EXIT
      curl -fL --retry 3 -o "$image" '${local.ingressd_url}'
      sudo -n install -D -m 0644 "$image" /var/lib/extensions/ingressd.raw
      sudo -n install -D -m 0600 "$HOME/ingressd-config.raw" /var/lib/confexts/ingressd-config.raw
      rm -f "$HOME/ingressd-config.raw"
      sudo -n systemd-sysext refresh
      sudo -n systemd-confext refresh
      sudo -n systemctl daemon-reload
      sudo -n systemctl restart ingressd.service
      sudo -n systemctl is-active ingressd.service
      sudo -n tailscale login --auth-key '${tailscale_tailnet_key.enrollment.key}' --accept-routes
    SH
    ]
  }
}
