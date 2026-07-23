# Security model

- Remote snapshots are read-only operations.
- PostgreSQL operations run `SHOW server_version_num` as a read-only preflight.
  Dumps use the source server major; restores use the archive creator major.
  Tools can run from a complete host installation or an ephemeral Docker image.
- Restoring a newer PostgreSQL snapshot into an older local server displays a
  compatibility warning. DBS first snapshots the current local database and
  automatically restores it if the requested restore fails.
- Local restores require confirmation unless `--yes` is supplied.
- Local PostgreSQL restore force-closes connections to the exact detected
  database, drops and recreates that database, and restores without `--clean`.
  The archive is applied with `--single-transaction --exit-on-error`; a restore
  error rolls back archive changes instead of leaving a partially applied
  restore.
- Remote PostgreSQL restore uses `--clean --if-exists` inside a single
  transaction and exits on the first error. It never uses the local database
  recreation path.
- MySQL/MariaDB restore drops and recreates the exact quoted destination
  database before importing the snapshot.
- A remote restore always requires `--to`, confirmation, and the exact typed
  destination database name. `--yes` never bypasses these gates.
- Dumps are validated as non-empty, stored with a SHA-256 checksum, and checked
  again before restore.
- Snapshot deletion moves both the dump and metadata to `~/.Trash/dbs` instead
  of permanently removing them.
- Database clients are invoked with executable and argument arrays, never a
  shell command string.
- Passwords are passed only through the child process environment.
- Connection URLs, passwords, tokens, and resolved 1Password values are not
  written to logs or snapshot metadata.
- `dbs connections add` and `edit` read the connection value without terminal
  echo and do not require it as a command-line argument.
- `.dbsync.yml` is strictly validated because it is intended for version
  control. Remote credentials belong only in the global configuration.

DBS orchestrates logical dumps. It is not a replacement for physical backups,
WAL/PITR, server retention, or managed backup services.

Stop the local application and background workers before a local restore so
they cannot reconnect or recreate tables between database recreation and
archive import.

Before the first remote restore, inspect the project and destination profile
with `dbs connections list`, validate it with
`dbs connections test <profile>`,
inspect the displayed restore plan, and confirm that the snapshot is from the
intended source. Keep server-side backups and recovery procedures in place even
when using DBS successfully.
