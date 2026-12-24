# Custom DNS Sync Service

Sync a shared list of hostname → IP mappings from a central server into each machine's OS hosts file.

## Components

- **Server** — HTTP CRUD API + WebSocket push, Postgres-backed, distributed as a Docker image
- **Client** — background service that listens for updates and rewrites a managed section of the hosts file

## Server API

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/api/v1/version` | Current list version |
| `GET` | `/api/v1/entries` | Full list + version |
| `POST` | `/api/v1/entries` | Create `{ "hostname", "ip" }` |
| `PUT` | `/api/v1/entries/{hostname}` | Update `{ "ip" }` |
| `DELETE` | `/api/v1/entries/{hostname}` | Delete |
| `GET` | `/ws` | WebSocket; pushes `{ "version" }` on changes |
| `GET` | `/healthz` | Health check |

No authentication.

## Database setup

On a fresh database, apply the schema:

```bash
psql "$DATABASE_URL" -f deploy/sql/init.sql
```

Docker Compose mounts this file into Postgres `docker-entrypoint-initdb.d/` so it runs automatically on first boot (empty volume only).

## Run server with Docker Compose

```bash
cd deploy/docker
docker compose up --build -d
```

Server listens on `http://localhost:8080`. Postgres is exposed on `5432`.

Config used in Compose: [`deploy/docker/server.docker.yaml`](deploy/docker/server.docker.yaml).

## Run server locally

1. Ensure Postgres is up and `deploy/sql/init.sql` has been applied.
2. Edit [`configs/server.yaml`](configs/server.yaml) with your DSN.
3. Build and run:

```bash
go run ./cmd/server -config configs/server.yaml
```

Environment variables override YAML values (defaults < file < env):

| Variable | Config key |
|----------|------------|
| `CUSTOM_DNS_LISTEN` | `listen` |
| `CUSTOM_DNS_DATABASE` | `database` |

The AdGuard Home plugin has its own variables, listed below.

## AdGuard Home plugin

The server can push its entries to an [AdGuard Home](https://github.com/AdguardTeam/AdGuardHome) instance as DNS rewrites, so devices without the client resolve them too. Enable it in the server config:

```yaml
plugins:
  adguardhome:
    enabled: true
    url: "http://adguard.lan:3000"
    username: "admin"
    password: "secret"
    sync_interval_seconds: 60
    prune: false
```

| Variable | Config key (under `plugins.adguardhome`) |
|----------|------------|
| `CUSTOM_DNS_ADGUARD_ENABLED` | `enabled` |
| `CUSTOM_DNS_ADGUARD_URL` | `url` |
| `CUSTOM_DNS_ADGUARD_USERNAME` | `username` |
| `CUSTOM_DNS_ADGUARD_PASSWORD` | `password` |
| `CUSTOM_DNS_ADGUARD_SYNC_INTERVAL_SECONDS` | `sync_interval_seconds` |
| `CUSTOM_DNS_ADGUARD_PRUNE` | `prune` |

The sync is one-way, with CustomDNS as the source of truth. It runs on startup, after every API change, and every `sync_interval_seconds` to undo edits made in AdGuard Home.

- **Hostnames in CustomDNS** get exactly one enabled rewrite. Any other rewrite for the same hostname is replaced, including ones you created by hand.
- **Hostnames deleted from CustomDNS** are deleted from AdGuard Home.
- **All other rewrites** are left alone, unless `prune: true`, which deletes every rewrite that is not in CustomDNS.

Managed hostnames are tracked in the `adguard_managed` table, which the server creates if it is missing. Disabling the plugin leaves the existing rewrites in place.

The CustomDNS API has no authentication, so with this plugin anyone who can reach it can change DNS answers for every device that uses AdGuard Home. Keep it on a trusted network.

## Client

Configure [`configs/client.yaml`](configs/client.yaml), then:

```bash
# Run the background daemon (needs permission to write the hosts file)
sudo go run ./cmd/client -- serve -config configs/client.yaml

# In another terminal
custom-dns status
custom-dns sync
custom-dns stop
```

Environment overrides:

| Variable | Config key |
|----------|------------|
| `CUSTOM_DNS_SERVER_URL` | `server_url` |
| `CUSTOM_DNS_HOSTS_FILE` | `hosts_file` |
| `CUSTOM_DNS_POLL_INTERVAL_SECONDS` | `poll_interval_seconds` |

### Hosts file section

The client manages a delimited block:

```
# BEGIN CUSTOM-DNS v=3 synced=2026-08-01T12:00:00Z
10.0.0.5 app.local
# END CUSTOM-DNS
```

### Windows

- Install as a service: run [`deploy/windows/install-service.bat`](deploy/windows/install-service.bat) as Administrator (Command Prompt). The `serve` command speaks the Windows Service Control Manager protocol so the service is marked Running/Stopped correctly.
- System tray: `custom-dns tray` (right-click for Sync / Status / Start / Stop / Quit)
- CLI commands work the same as on other platforms
- Rebuild for Windows after pulling SCM support: `GOOS=windows GOARCH=amd64 go build -o custom-dns.exe ./cmd/client`

### Linux (systemd user unit)

```bash
mkdir -p ~/.config/custom-dns ~/.config/systemd/user
cp configs/client.yaml ~/.config/custom-dns/
cp deploy/systemd/custom-dns.service ~/.config/systemd/user/
# Install binary to /usr/local/bin/custom-dns
systemctl --user daemon-reload
systemctl --user enable --now custom-dns.service
```

Writing `/etc/hosts` typically still requires elevated privileges (capabilities, root service, or writable hosts path via `hosts_file` in config for testing).

### macOS (launchd)

See [`deploy/launchd/com.customdns.client.plist`](deploy/launchd/com.customdns.client.plist).

## Build

```bash
go build -o bin/custom-dns-server ./cmd/server
go build -o bin/custom-dns ./cmd/client
```

Cross-compile examples:

```bash
GOOS=windows GOARCH=amd64 go build -o bin/custom-dns.exe ./cmd/client
GOOS=linux GOARCH=amd64 go build -o bin/custom-dns-linux ./cmd/client
```

## Layout

```
cmd/server          Server entrypoint
cmd/client          Client CLI / daemon / tray
internal/api        Shared JSON types
internal/server     HTTP, WebSocket, store, config, plugins
internal/client     Sync, hosts writer, IPC, tray
deploy/sql          init.sql for fresh databases
deploy/docker       Dockerfile + Compose
deploy/systemd      Linux unit
deploy/launchd      macOS LaunchAgent
deploy/windows      Service install script
configs             Example YAML configs
```
