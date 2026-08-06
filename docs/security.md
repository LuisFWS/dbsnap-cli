# Security model

- Remote snapshots are read-only operations.
- PostgreSQL operations run `SHOW server_version_num` as a read-only preflight.
  Dumps use the source server major; restores with version metadata use the
  archive creator major. Legacy snapshots without that metadata warn and use
  the newest available client, with PostgreSQL 18 as the Docker baseline. Tools
  can run from a complete host installation or an ephemeral Docker image.
- Use only trusted Docker images. The container receives `PGPASSWORD` through
  its environment and access to the relevant snapshot directory. Restore mounts
  are read-only; dump operations require write access. A custom image can read
  those values while it runs.
- Restoring a newer PostgreSQL snapshot into an older local server displays a
  compatibility warning. DBSnap CLI first snapshots the current local database with
  tools matching that local server and automatically restores it with the same
  toolchain if the requested restore fails.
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
- Passwords are passed only through the child process environment. DBSnap CLI does not
  place them in command arguments, but a selected database client or Docker
  image necessarily receives them.
- DBSnap CLI does not intentionally write connection URLs, passwords, tokens, or
  resolved 1Password values to its output or snapshot metadata. Output produced
  by the selected database client is forwarded to the terminal; a malicious or
  misconfigured client or image can disclose data it receives.
- `dbs connections add` and `edit` read the connection value without terminal
  echo and do not require it as a command-line argument.
- Custom command bodies are displayed before execution so they can be reviewed.
  Do not store secrets in command strings because the terminal, invoked shell,
  and child process receive them.
- `.dbsync.yml` is strictly validated and accepts only `op://` project
  connection references. Direct connection URLs are restricted to the private
  global configuration.

DBSnap CLI orchestrates logical dumps. It is not a replacement for physical backups,
WAL/PITR, server retention, or managed backup services.

Stop the local application and background workers before a local restore so
they cannot reconnect or recreate tables between database recreation and
archive import.

Before the first remote restore, inspect the project and destination profile
with `dbs connections list`, validate it with
`dbs connections test <profile>`,
inspect the displayed restore plan, and confirm that the snapshot is from the
intended source. Keep server-side backups and recovery procedures in place even
when using DBSnap CLI successfully.
