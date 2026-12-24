-- Custom DNS Sync Service — base schema for a fresh database.
-- Apply with: psql "$DATABASE_URL" -f deploy/sql/init.sql
-- Docker Compose mounts this into docker-entrypoint-initdb.d/ on first boot.

CREATE TABLE IF NOT EXISTS dns_entries (
    hostname   text PRIMARY KEY,
    ip         text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS meta (
    key   text PRIMARY KEY,
    value text NOT NULL
);

INSERT INTO meta (key, value)
VALUES ('list_version', '0')
ON CONFLICT (key) DO NOTHING;

-- Hostnames the AdGuard Home plugin manages, per AdGuard Home instance.
CREATE TABLE IF NOT EXISTS adguard_managed (
    instance text NOT NULL,
    hostname text NOT NULL,
    PRIMARY KEY (instance, hostname)
);
