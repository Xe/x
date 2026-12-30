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
  ingressd_bootstrap_url = "https://files.xeiaso.net/pkg/sysupdate/stable/verity/bootstrap/ingressd/amd64/ingressd-updates.raw"
}

resource "terraform_data" "ingressd" {
  for_each = {
    vidraal = vultr_instance.vidraal
    xaela   = vultr_instance.xaela
  }

  triggers_replace = [
    each.value.id,
    local.ingressd_bootstrap_url,
    filesha256("./confexts/yeetfile.js"),
  ]

  connection {
    type    = "ssh"
    host    = each.value.main_ip
    user    = "xe"
    agent   = true
    timeout = "10m"
  }

  provisioner "local-exec" {
    command = <<-SH
      (cd confexts && go run github.com/TecharoHQ/yeet/cmd/yeet@v0.14.0)
      fsck.erofs ./confexts/var/ingressd-config_1.0.0_all_confext.raw
    SH
  }

  provisioner "file" {
    source      = "./confexts/var/ingressd-config_1.0.0_all_confext.raw"
    destination = "ingressd-config.raw"
  }

  provisioner "remote-exec" {
    inline = [<<-SH
      set -eu
      bootstrap=/var/lib/confexts/ingressd-updates.raw
      if [ ! -s "$bootstrap" ]; then
        image=$(mktemp)
        trap 'rm -f "$image"' EXIT
        curl -fsSL --retry 3 -o "$image" '${local.ingressd_bootstrap_url}'
        test -s "$image"
        sudo -n install -D -m 0644 "$image" "$bootstrap.tmp"
        sudo -n mv "$bootstrap.tmp" "$bootstrap"
      fi

      sudo -n install -D -m 0600 "$HOME/ingressd-config.raw" /var/lib/confexts/ingressd-config.raw
      sudo -n systemd-confext refresh --always-refresh=yes
      sudo -n systemctl daemon-reload
      sudo -n systemctl start hydaelyn-yeet-timers.service
      sudo -n systemctl start yeet-sysupdate@ingressd.service
      sudo -n systemd-sysext refresh --always-refresh=yes
      sudo -n systemctl daemon-reload
      sudo -n systemctl restart ingressd.service
      sudo -n systemctl is-active ingressd.service
      sudo -n tailscale login --auth-key '${tailscale_tailnet_key.enrollment.key}' --accept-routes
    SH
    ]
  }

  # provisioner "file" {
  #   source      = local.ingressd_confext
  #   destination = "ingressd-config.raw"
  # }

  # provisioner "remote-exec" {
  #   inline = [<<-SH
  #     set -eu
  #     image=$(mktemp)
  #     trap 'rm -f "$image"' EXIT
  #     curl -fL --retry 3 -o "$image" '${local.ingressd_url}'
  #     sudo -n install -D -m 0644 "$image" /var/lib/extensions/ingressd.raw
  #     sudo -n install -D -m 0600 "$HOME/ingressd-config.raw" /var/lib/confexts/ingressd-config.raw
  #     rm -f "$HOME/ingressd-config.raw"
  #     sudo -n systemd-sysext refresh
  #     sudo -n systemd-confext refresh
  #     sudo -n systemctl daemon-reload
  #     sudo -n systemctl restart ingressd.service
  #     sudo -n systemctl is-active ingressd.service
  #     sudo -n tailscale login --auth-key '${tailscale_tailnet_key.enrollment.key}' --accept-routes
  #   SH
  #   ]
  # }
}
