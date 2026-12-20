# Sakurajima

Sakurajima routes HTTP requests by hostname. It can terminate TLS and proxy to HTTP, HTTPS, h2c or Unix sockets.

## Install the system extension

Merge the Sakurajima sysext on the host. Confirm that `/usr/bin/sakurajima -version` prints the expected module version.
The image includes `sakurajima.service` and an [example configuration](sakurajima.hcl) at
`/usr/share/doc/sakurajima/sakurajima.hcl.example`. The host owns the active configuration.

As root, create `/etc/within.website/x/sakurajima.hcl`. For example, use the following settings.

```hcl
bind {
  http    = ":80"
  https   = ":443"
  metrics = "127.0.0.1:3036"
}

logging {
  access_log   = "/var/log/sakurajima/access.log"
  max_size_mb  = 100
  max_backups  = 7
  compress     = true
}
```

Keep the metrics listener private. It also serves health information.
The unit creates the log directory and runs with a dynamic user.
Give that user read access to the configuration. Only administrators should have write access.

## Add a domain

The main file can include domains. You can also create
`/etc/within.website/x/sakurajima.d/app.hcl` for an application.

```hcl
domain "app.example.org" {
  tls {
    cert = "/etc/within.website/x/app.crt"
    key  = "/etc/within.website/x/app.key"
  }

  target               = "http://127.0.0.1:3000"
  health_target        = "http://127.0.0.1:3000/healthz"

  timeouts {
    dial            = "5s"
    response_header = "10s"
    idle            = "90s"
  }
}
```

Replace the example hostname and addresses. Point the health check at the backend.
Only administrators should control the domain files. Targets can include loopback and private addresses.

Use the full certificate chain and matching PEM key. Keep the key readable only by root and a dedicated group, for example `sakurajima-tls`.
Create the group and give it read access to the key. Run `systemctl edit sakurajima.service` and add the following override.

```ini
[Service]
SupplementaryGroups=sakurajima-tls
```

Preserve these permissions when renewing the certificate. Reload the service after replacing both files.

## Use automatic certificates

For ACME, replace the domain's TLS block with `tls { autocert = true }`.
Add an `autocert` block to the main configuration.

```hcl
autocert {
  s3_bucket     = "your-private-bucket"
  s3_prefix     = "sakurajima/staging"
  email         = "admin@example.org"
  directory_url = "https://acme-staging-v02.api.letsencrypt.org/directory"
}
```

Configure the AWS SDK region and credentials for the service. Allow it to get, put and delete objects under the cache prefix.

Test issuance against staging. For production, remove `directory_url` and use a separate directory or prefix to avoid serving staging certificates.

## Start and verify

Run these commands as root.

```sh
cd /etc/within.website/x
sakurajima -check -config /etc/within.website/x/sakurajima.hcl
systemctl daemon-reload
systemctl enable --now sakurajima.service
curl -fsS http://127.0.0.1:3036/readyz
curl -fsS http://127.0.0.1:3036/backends
curl --resolve app.example.org:443:127.0.0.1 https://app.example.org/
```

Use your real hostname and a trusted certificate for the HTTPS check.
The configuration check cannot confirm the service user's permissions or test ACME issuance.
Check the journal if startup fails.

- `/readyz` and `/healthz` report the proxy's own status.
- `/backends` returns 503 while checks are pending or any backend is unhealthy. A successful check requires a 2xx response.
- `/metrics` exposes Prometheus metrics. Update dashboards from the old `techaro_osiris_` prefix.
  Use `techaro_sakurajima_requests_total`, `techaro_sakurajima_request_duration_seconds`,
  `techaro_sakurajima_unresolved_requests_total` and `techaro_sakurajima_requests_rejected_by_limits_total`.
  Custom HTTP methods share the `OTHER` label.

## Change routes

Sakurajima reads the main file and the optional sibling directory with the `.hcl` extension replaced by `.d`.
The directory accepts domain blocks only. Sakurajima reads `*.hcl` files in filename order.
Duplicate domains are invalid, including names that differ only in case or a trailing dot.

Save a copy of the working configuration outside the directory. Add, replace or remove domain files, then check the configuration and reload.

```sh
cd /etc/within.website/x
sakurajima -check -config /etc/within.website/x/sakurajima.hcl && systemctl reload sakurajima.service
journalctl -u sakurajima.service -n 30 --no-pager
```

Reload sends SIGHUP. Check the journal for completion and verify the affected routes.
An invalid reload keeps the previous configuration in memory. Restore the files before restarting.
Changes to listener addresses require a restart.

## Request handling

Sakurajima discards incoming `Forwarded`, `X-Forwarded-*` and `X-Real-IP` headers.
It sets `X-Real-IP` and `X-Forwarded-For` from the direct peer, plus `X-Forwarded-Host` and `X-Forwarded-Proto` from the request.
If you put another proxy in front, the backend sees that proxy's address.
Configure backends to accept these headers only from Sakurajima.

The listeners allow 10 seconds for headers, 2 minutes for reading the request and 5 minutes for writing the response.
Idle connections time out after 90 seconds. Test long uploads and streaming responses against these limits.
On shutdown the service allows 30 seconds for active requests to finish.

Backend checks run every 15 seconds with a 5-second timeout per GET.
They verify TLS certificates, reject redirects and request `/` for Unix sockets.
A failed check affects the backend report only. The proxy continues to route requests to that domain.
