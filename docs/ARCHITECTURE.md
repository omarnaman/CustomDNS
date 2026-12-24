# Architecture

CustomDNS keeps a single shared list of `hostname → IP` mappings in Postgres and
propagates it to every subscribed machine, which rewrites a managed block inside
its own OS hosts file. There are two binaries — `custom-dns-server` and
`custom-dns` (the client) — sharing wire types from `internal/api`.

## System overview

```mermaid
flowchart LR
    ADMIN["Admin / script<br/>curl, internal tooling"]

    subgraph SRV["Server — cmd/server, port 8080"]
        direction TB
        API["httpapi.Server<br/>REST /api/v1/*<br/>/healthz"]
        HUB["ws.Hub<br/>GET /ws<br/>fan-out to all clients"]
        STORE["store.Store<br/>pgx pool, one tx per write"]
        API -->|CRUD| STORE
        API -->|BroadcastVersion| HUB
    end

    subgraph PG["PostgreSQL"]
        direction TB
        T1[("dns_entries<br/>hostname PK, ip, updated_at")]
        T2[("meta<br/>list_version counter")]
    end

    subgraph CLIENTS["Client machines"]
        direction TB
        CA["Machine A<br/>custom-dns serve"]
        CB["Machine B<br/>custom-dns serve"]
        CC["Machine C<br/>custom-dns serve"]
    end

    ADMIN -->|"POST / PUT / DELETE /api/v1/entries"| API
    STORE --> T1
    STORE --> T2

    HUB -.->|"version event, pushed to every client"| CLIENTS
    CLIENTS -->|"GET /api/v1/version, then /api/v1/entries"| API
```

The server is stateless apart from Postgres. Every write is a single transaction
that mutates `dns_entries` **and** increments `meta.list_version`, so the version
is always consistent with the list. `ws.Hub` then pushes `{"version": N}` to all
open sockets. The push carries only the version number, never the entries — each
client pulls the authoritative list itself.

## Client internals

```mermaid
flowchart TB
    subgraph CLIENT["Client machine — cmd/client"]
        direction TB

        CLI["custom-dns CLI<br/>sync / status / stop"]
        TRAY["Windows tray<br/>custom-dns tray"]
        IPC["ipc listener<br/>unix socket or named pipe"]

        subgraph DAEMON["daemon.Daemon — custom-dns serve"]
            direction TB
            SYNC["sync.Service<br/>WS listener + poll fallback"]
            HOSTS["hosts.Apply<br/>rewrites managed block"]
            SYNC --> HOSTS
        end

        SVC["OS service layer<br/>systemd / launchd / Windows SCM"]
        FILE[/"OS hosts file<br/>/etc/hosts or drivers/etc/hosts"/]

        CLI --> IPC
        TRAY --> IPC
        IPC --> DAEMON
        HOSTS --> FILE
        SVC -.->|launches| DAEMON
        CLI -->|"start / stop when no daemon answers"| SVC
    end

    SERVER["Server<br/>REST + WebSocket"]
    SYNC <-->|"/ws version push<br/>GET /version + /entries"| SERVER
```

- **`sync.Service`** owns the sync loop: force-sync once on start, then hold a
  WebSocket connection to `/ws`. Each version push — or the periodic
  `poll_interval_seconds` fallback when the socket is down — calls `SyncNow`,
  which compares versions and, only if the remote is newer, fetches
  `/api/v1/entries` and applies it.
- **`hosts.Apply`** rewrites only the text between `# BEGIN CUSTOM-DNS v=… synced=…`
  and `# END CUSTOM-DNS`, leaving everything else in the hosts file untouched.
- **`daemon.Daemon`** runs the syncer and the IPC listener side by side, so
  `custom-dns sync|status|stop` are just IPC round-trips into the live daemon.
  `start`/`stop` fall back to the OS service manager when no daemon answers.

## Update propagation

```mermaid
sequenceDiagram
    autonumber
    participant Admin
    participant API as httpapi.Server
    participant DB as Postgres
    participant Hub as ws.Hub
    participant CA as Client A
    participant CB as Client B

    Note over CA,CB: Both hold a WebSocket to /ws

    Admin->>API: POST /api/v1/entries
    API->>DB: INSERT entry + bump list_version (one tx)
    DB-->>API: new version v
    API-->>Admin: 201 Created, version v

    API->>Hub: BroadcastVersion(v)
    par fan-out to every connected client
        Hub-->>CA: version event v
    and
        Hub-->>CB: version event v
    end

    CA->>API: GET /api/v1/version
    API-->>CA: v, newer than local
    CA->>API: GET /api/v1/entries
    API-->>CA: version + entries
    CA->>CA: hosts.Apply rewrites managed block

    CB->>API: GET /api/v1/version
    API-->>CB: v, newer than local
    CB->>API: GET /api/v1/entries
    API-->>CB: version + entries
    CB->>CB: hosts.Apply rewrites managed block

    Note over CA,CB: Socket down: clients poll<br/>every poll_interval_seconds
```

## Server plugins

`internal/server/plugin` runs optional integrations inside the server process.
A plugin implements `Name`, `Run(ctx)` and a non-blocking `Notify(version)`;
`plugin.Manager` starts the enabled ones and `httpapi.Server` notifies them after
every write, alongside the WebSocket broadcast.

**`adguardhome`** mirrors the entry list into AdGuard Home's DNS rewrites. Each
sync reads the full list from the store and the full rewrite list from AdGuard
Home, then applies the difference, so a missed notification or a manual edit is
corrected by the next periodic run. The hostnames it manages are recorded in
`adguard_managed` before anything is written. That is how it can delete its own
rewrites later without touching unrelated ones.

## Deployment topology

- **Server** — `deploy/docker/docker-compose.yml` brings up `postgres:16-alpine`
  (schema seeded from `deploy/sql/init.sql` on first boot) plus the server
  container. Config comes from `deploy/docker/server.docker.yaml`, overridable
  with `CUSTOM_DNS_LISTEN` / `CUSTOM_DNS_DATABASE`. The API has no
  authentication — it assumes a trusted network.
- **Clients** — one `custom-dns serve` process per machine, installed as a
  platform service: `deploy/systemd/custom-dns.service` (Linux user unit),
  `deploy/launchd/com.customdns.client.plist` (macOS), or
  `deploy/windows/install-service.bat` (Windows SCM, via `internal/client/winsvc`).
  Writing the OS hosts file requires elevated privileges on every platform.

## Repo layout

```
cmd/server              Server entrypoint: config → store → httpapi → ws.Hub
cmd/client              Client CLI: serve / sync / status / start / stop / tray
internal/api            Shared JSON wire types (Entry, requests, VersionEvent)
internal/server         config, httpapi (REST), ws (Hub), store (pgx/Postgres), plugin
internal/client         config, sync, hosts, daemon, ipc, tray, winsvc
deploy/sql              init.sql schema for a fresh database
deploy/docker           Dockerfile + Compose for server + Postgres
deploy/systemd          Linux user unit
deploy/launchd          macOS LaunchAgent
deploy/windows          Windows service install script
configs                 Example server.yaml / client.yaml
```
