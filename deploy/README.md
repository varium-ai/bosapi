# Community deployment

The supported default is one source-built Docker Compose stack: application,
MySQL 8.4 and Redis 7.4. The application image includes the frontend and serves it
directly. A Docker-ready host needs Compose v2, Buildx, Bash, OpenSSL and curl.

## Start a new instance

```sh
./deploy/stack.sh init
# Edit deploy/stack.env privately if custom settings are needed.
./deploy/stack.sh up --source
./deploy/stack.sh status
curl --fail http://127.0.0.1:18080/health/ready
```

`up` also initializes missing configuration. Existing service credentials are
preserved. Read the administrator credentials from `deploy/stack.env` privately;
never paste the file into an issue. Local deployments default to
`BOS_ENFORCE_ADMIN_MFA=false` for quick onboarding; enroll MFA in the console or
set `BOS_ENFORCE_ADMIN_MFA=true` before exposing the console publicly. For
guided Docker detection on macOS/Linux, run `./install.sh`; on Windows
PowerShell, run `.\install.ps1` (and `.\install.ps1 -Share` for Cloudflare
Tunnel sharing).

## HTTPS and static delivery

Keep the application loopback-bound behind a trusted HTTPS reverse proxy. The
optional `compose.https.yml` and `Caddyfile` provide one configuration path; inspect
their domain and port requirements before enabling them. Set `BOS_PRIMARY_DOMAIN`
to the intended public HTTPS address. Check proxy body and timeout settings for
large or streaming model requests.

### Traefik v3 or Cloudflare Tunnel

Use **one** proxy in place of the optional Caddy stack. The examples assume the
proxy runs on the same host as BOS API and the app stays on
`127.0.0.1:18080`. In a container, that address means the container itself; do
not fix this by exposing the backend publicly. Set `BOS_PRIMARY_DOMAIN` to the
public HTTPS origin and keep BOS API authentication and Key checks enabled.

- **Traefik:** copy and edit the [static configuration](reverse-proxy/traefik-static.example.yml)
  and [dynamic configuration](reverse-proxy/traefik-dynamic.example.yml). Replace
  the hostname, certificate, private-key path, and absolute file-provider path.
  Run Traefik with `traefik --configFile=/path/to/traefik-static.yml`.
  A negative `flushInterval` forwards each write immediately; a zero entry-point
  `writeTimeout` avoids cutting off a long response at a fixed deadline. Review
  this timeout for your deployment and keep other request limits in place. See
  [Traefik response forwarding](https://doc.traefik.io/traefik/routing/services/).
- **Cloudflare Tunnel (zero-config sharing for local hosts):** if you do not
  have a cloud server and want to share scoped gateway keys with friends or
  teammates, run `./deploy/stack.sh share`. It starts an isolated `cloudflared`
  container on the internal Docker network (`compose.tunnel.yml`) and prints a
  free temporary `https://<random>.trycloudflare.com` Base URL without opening
  any host ports. Run `./deploy/stack.sh share-url` to reprint the URL and
  `./deploy/stack.sh share-stop` to close public access. For a persistent
  custom domain, set `BOS_CLOUDFLARE_TUNNEL_TOKEN` in `deploy/stack.env`
  (pointing your Cloudflare Zero Trust Public Hostname service to
  `http://app:8081`) before running `./deploy/stack.sh share`.
- **Cloudflare Tunnel (locally managed host daemon):** use a named, locally managed tunnel and edit the
  [ingress example](reverse-proxy/cloudflared-config.example.yml) with your
  hostname, tunnel UUID and private credentials-file path. Validate it with
  `cloudflared tunnel --config /path/to/config.yml ingress validate`.
  Keep chunked transfer enabled. The origin TCP keepalive is not an SSE
  heartbeat and does not extend Cloudflare edge delays or limits. Traffic
  between the connector and this same-host loopback origin is HTTP; do not
  use this HTTP origin example across hosts. See the
  [Cloudflare origin parameters](https://developers.cloudflare.com/tunnel/reference/origin-parameters/).

Do not enable Traefik's insecure forwarded-header mode or treat
`X-Forwarded-For` or `X-Real-IP` from arbitrary clients as authoritative. If a
separate trusted proxy is in front of Traefik, configure only its exact trusted
addresses. Keep the BOS API origin inaccessible to clients so they cannot
bypass the proxy's header handling. Do not add a buffering middleware or
transform SSE to WebSocket; SSE is an HTTP response. A separate WebSocket or
HTTP/2 idle setting does not change the SSE response deadline.

To check streaming, use your installation's authorized model with a streaming
request and inspect it with `curl -N`: events should reach the client while
generation is still in progress. Check both a short request and a longer one
before changing your existing proxy. Never put an actual Key in a shared log.

The default `BOS_WEB_DELIVERY=go` needs no host static root. Operators choosing
host Nginx static delivery should follow [STATIC_WEB.md](STATIC_WEB.md). Host
monitoring is optional and described in [monitor/README.md](monitor/README.md).

## Operations

- `./deploy/stack.sh up --source`: build and deploy this checkout; never fetch Git.
- `./deploy/stack.sh start`: start existing configured images.
- `./deploy/stack.sh logs`: inspect service logs without sharing secrets.
- `./deploy/stack.sh share`: start a free Cloudflare Tunnel HTTPS URL for sharing this local instance.
- `./deploy/stack.sh share-url`: show the active Cloudflare Quick Tunnel URL.
- `./deploy/stack.sh share-stop`: stop and remove the Cloudflare Tunnel container.
- `./deploy/stack.sh down`: stop services, retaining named data volumes.
- `./deploy/stack.sh up --image YOUR_IMAGE`: opt into an explicitly selected image.

No official community image registry is selected in this preparation snapshot.
Use the source workflow until release images and their provenance are confirmed.
Community upgrades use the manual source or explicitly selected image workflow
above. Online system updates and host updater agents are excluded.

Back up MySQL, gateway data and the original environment file before upgrades.
Database migrations can prevent an old image from reading new data; do not assume
that changing images reverses a migration. Never generate replacement encryption
keys for existing encrypted data. Test restoration on a disposable instance.

Blue/green, HA and failover controllers are excluded. The community schema is for
new databases and must not be applied to a commercial database.
