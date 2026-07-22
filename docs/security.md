# Security model

- Remote snapshots are read-only operations.
- Local restores require confirmation unless `--yes` is supplied.
- A remote restore always requires `--to`, confirmation, and the exact typed
  destination database name. `--yes` never bypasses these gates.
- Dumps are validated as non-empty, stored with a SHA-256 checksum, and checked
  again before restore.
- Database clients are invoked with executable and argument arrays, never a
  shell command string.
- Passwords are passed only through the child process environment.
- Connection URLs, passwords, tokens, and resolved 1Password values are not
  written to logs or snapshot metadata.
- `.dbsync.yml` is strictly validated because it is intended for version
  control. Remote credentials belong only in the global configuration.

DBS orchestrates logical dumps. It is not a replacement for physical backups,
WAL/PITR, server retention, or managed backup services.
