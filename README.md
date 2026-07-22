# DBS

DBS is a macOS-first CLI for safe PostgreSQL and MySQL/MariaDB snapshots and
remote-to-local synchronization. It uses the native database clients and ships
as a single Go binary.

The CLI orchestrates native database clients; it does not implement a backup
format of its own. Remote connection profiles belong in the global DBS
configuration. Project `.dbsync.yml` files must never contain remote
credentials, connection URLs, or `op://` references.

## Install

```bash
go install github.com/LuisFWS/dbs/cmd/dbs@latest
```

DBS requires the matching native clients: `pg_dump`/`pg_restore`/`psql` or
`mariadb-dump`/`mariadb` with MySQL client fallbacks. Install and authenticate
the 1Password CLI only when using `op://` references.

## Usage

```bash
dbs                         # interactive menu
dbs init                    # configure the current project
dbs pull [profile]          # remote snapshot, then guarded local restore
dbs snapshot <profile>      # read-only remote snapshot
dbs restore <snapshot>      # guarded local restore
dbs restore <snapshot> --to <profile>  # reinforced remote restore
dbs list
dbs connections
dbs config show
dbs doctor
```

See [configuration](docs/configuration.md) and [security](docs/security.md).
