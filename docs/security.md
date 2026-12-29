# Security model

- Remote snapshots are read-only operations.
- PostgreSQL operations run `SHOW server_version_num` as a read-only preflight.
  Dumps use the source server major; restores with version metadata use the
  archive creator major. Legacy snapshots without that metadata warn and use
  the newest available client, with PostgreSQL 18 as the Docker baseline. Tools
  can run from a complete host installation or an ephemeral Docker image.
- PostgreSQL probes, dumps, and restores share the same validated TLS policy.
  Supported URL options are applied through the child environment; unsupported
  or repeated options fail before connecting. A database name cannot contain
  another libpq connection string that would override that policy. SSH routing
  preserves the original database hostname for certificate verification.
  Docker rejects host certificate paths and strict hostname verification over
  a local gateway/tunnel; use host PostgreSQL tools for these configurations.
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
- Interrupting an operation (Ctrl+C, termination, or a closed terminal) stops it
  and closes its tunnel. If a local restore had already started, the safety
  backup is restored before exiting. A forced kill (`SIGKILL`) cannot do this.
- Dumps are validated as non-empty, stored with a SHA-256 checksum, and checked
  again before restore.
- Snapshot deletion moves both the dump and metadata to `~/.Trash/dbs` instead
  of permanently removing them.
- Database clients are invoked with executable and argument arrays, never a
  shell command string.
- SSH tunnels use the system OpenSSH client with a private control socket and
  a local port bound only to `127.0.0.1`. Each operation owns its SSH process
  and closes it on completion, error, or interruption. Server host keys must
  already be trusted; host-key checking remains strict. Authentication uses
  keys or an agent, including 1Password; SSH password and passphrase prompts
  are disabled. Agent forwarding, X11 forwarding, configured port forwards,
  and local commands are disabled for the tunnel's master connection.
- With `ssh.docker`, read-only `docker ps` and `docker network` queries run on the
  SSH server through the same connection. The service name is validated before it
  becomes part of a remote command, and remote error output is not displayed.
- Passwords are passed only through the child process environment. DBSnap CLI does not
  place them in command arguments, but a selected database client or Docker
  image necessarily receives them.
- Opening DBX sends only non-secret connection fields and a validated `sslmode`
  in the launch URL. Passwords and other URL options are not forwarded. Enter
  the password and any additional connection options directly in DBX.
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
