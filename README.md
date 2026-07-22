# DBS

DBS is a macOS-first CLI for safe PostgreSQL and MySQL/MariaDB snapshots and
remote-to-local synchronization.

The CLI orchestrates native database clients; it does not implement a backup
format of its own. Remote connection profiles belong in the global DBS
configuration. Project `.dbsync.yml` files must never contain remote
credentials, connection URLs, or `op://` references.

## Status

Initial bootstrap. Database discovery, snapshots, synchronization, and the
interactive workflow are still under development.
