---
name: DNS sync service
overview: Scaffold a Go monorepo with an HTTP+WebSocket DNS translation server (Postgres-backed, Dockerized) and a cross-platform client that syncs the OS hosts file, with a Windows tray UI and CLI control elsewhere.
todos:
  - id: server-core
    content: "Server: config, Postgres store, HTTP CRUD + version; ship base init SQL"
    status: completed
  - id: server-ws
    content: "Server: WebSocket hub; notify clients on list mutations"
    status: completed
  - id: server-docker
    content: Dockerfile + docker-compose mounting init SQL into Postgres
    status: completed
  - id: client-sync
    content: "Client: HTTP/WS sync and managed hosts-file section writer"
    status: completed
  - id: client-daemon-cli
    content: Client daemon, local IPC, CLI sync/status/start/stop
    status: completed
  - id: client-windows-tray
    content: Windows tray menu + service integration (build tags)
    status: completed
isProject: false
---

# Custom DNS Sync Service

## Stack (defaults)

- **Language:** Go (single binary server + clients, easy cross-compile, solid Windows tray / service story)
- **Realtime:** WebSocket push for list updates (clients can also poll version via HTTP)
- **Auth:** None — all HTTP and WebSocket endpoints are open (intended for trusted on-site networks)
- **Client Docker:** Not shipped — writing `/etc/hosts` or `C:\Windows\System32\drivers\etc\hosts` from a container is impractical; server-only Docker image

## Architecture

```mermaid
flowchart LR
  Admin[HTTP CRUD clients] --> Server
  ClientSvc[Client background service] -->|WS subscribe| Server
  ClientSvc -->|HTTP GET list/version| Server
  Server --> Postgres[(Postgres)]
  ClientSvc --> HostsFile[OS hosts file]
  Tray[Windows tray / CLI] -->|local IPC| ClientSvc
```



### Server

- REST CRUD for hostname → IP mappings (one row per hostname)
- Monotonic **list version** bumped on every create/update/delete
- `GET /version` for cheap checks; `GET /entries` returns full list + version
- WebSocket `GET /ws` notifies connected clients on version change (payload includes new version; clients then fetch list)
- Config file (YAML/TOML) with Postgres DSN and listen address
- Distributed as Docker image + `docker-compose` with Postgres

### Client

- Background process: connect WS, on notify (or startup) fetch list if remote version > local, rewrite managed hosts section
- Managed block delimited by markers, e.g.:

```
  # BEGIN CUSTOM-DNS v=<version> synced=<rfc3339>
  ...
  # END CUSTOM-DNS
  

```

- Platforms: Windows (tray right-click: sync / status / start-stop), Linux/macOS (CLI: `custom-dns sync|status|start|stop`)
- Local control via named pipe (Windows) / Unix socket (Unix) so tray/CLI talk to the running service
- Installable as OS service (Windows Service / systemd / launchd where feasible)

## Repo layout

```
/cmd/server/          # server main
/cmd/client/          # client daemon + CLI subcommands
/internal/server/     # HTTP, WS, store, config
/internal/client/     # sync, hosts file, IPC, tray (build tags)
/internal/api/        # shared API types
/deploy/docker/       # Dockerfile + compose for server
/deploy/sql/          # base schema init SQL for fresh databases
/configs/             # example server/client configs
```

## Server API (sketch)


| Method | Path                         | Purpose                                                |
| ------ | ---------------------------- | ------------------------------------------------------ |
| GET    | `/api/v1/version`            | `{ "version": N }`                                     |
| GET    | `/api/v1/entries`            | `{ "version": N, "entries": [{hostname, ip}] }`        |
| POST   | `/api/v1/entries`            | create                                                 |
| PUT    | `/api/v1/entries/{hostname}` | update IP                                              |
| DELETE | `/api/v1/entries/{hostname}` | delete                                                 |
| GET    | `/ws`                        | WebSocket; server pushes `{ "version": N }` on changes |


No authentication on any route.

## Postgres / initial setup

- Ship a base SQL file at `[deploy/sql/init.sql](deploy/sql/init.sql)` that creates the full schema on a fresh database:
  - `dns_entries (hostname text PK, ip text not null, updated_at timestamptz)`
  - `meta (key text PK, value text not null)` with seed row `list_version = 0`
  - Idempotent where practical (`CREATE TABLE IF NOT EXISTS`, `INSERT ... ON CONFLICT DO NOTHING` for the version seed)
- **Docker Compose:** mount `init.sql` into Postgres `docker-entrypoint-initdb.d/` so it runs automatically only when the data volume is empty (first boot)
- **Non-Docker / existing empty DB:** document applying the same file manually, e.g. `psql "$DATABASE_URL" -f deploy/sql/init.sql`
- The Go server assumes the schema already exists; it does not auto-migrate (init SQL is the source of truth for first-time setup)
- Version increment stays in the same transaction as each mutation

## Docker (server only)

- Multi-stage `Dockerfile`: build Go binary → minimal runtime image
- `docker-compose.yml`: server + Postgres, config/env for DSN, `init.sql` mounted for first-time DB init
- No client image

## Client UX

- **Windows:** system tray icon; right-click menu (Sync now, Status, Start/Stop service, Quit)
- **CLI (all platforms):** `custom-dns serve` (daemon), `sync`, `status`, `start`, `stop`
- Status shows last sync time + version (from hosts markers / local state)

## Implementation order

1. Base `deploy/sql/init.sql` + shared API types + server config, Postgres store, HTTP CRUD + version
2. WebSocket hub + notify on mutation
3. Server Dockerfile + compose (wire `init.sql` into Postgres first boot)
4. Client: fetch/sync hosts writer + version comment
5. Client daemon + local IPC + CLI commands
6. Windows tray (build-tagged) + OS service packaging notes/scripts

## Out of scope (unless you ask)

- Actual DNS protocol server (UDP/53) — this project syncs **hosts files**, not recursive DNS
- Client Docker image
- Authentication / RBAC (can be added later if needed)

