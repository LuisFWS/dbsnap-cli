# Security model

- Remote snapshots are read-only operations.
- Local restores require confirmation unless `--yes` is supplied.
- PostgreSQL restore cleans existing objects with `--clean --if-exists`.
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

Before the first remote restore, inspect the project and destination profile
with `dbs connections list`, validate it with
`dbs connections test <profile>`,
inspect the displayed restore plan, and confirm that the snapshot is from the
intended source. Keep server-side backups and recovery procedures in place even
when using DBS successfully.
