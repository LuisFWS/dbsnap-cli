# DBSnap CLI

DBSnap CLI is a macOS-first CLI for safe PostgreSQL and MySQL/MariaDB snapshots and
remote-to-local synchronization. It uses native database clients when
available, with an optional Docker fallback for PostgreSQL, and ships as a
single Go binary.

DBSnap CLI does not implement a backup format. It orchestrates `pg_dump`,
`pg_restore`, `mariadb-dump`, `mysqldump`, `mariadb`, and `mysql` using argument
arrays instead of shell commands.

## Requirements

- macOS on Apple Silicon or Intel.
- Go 1.23 or newer when installing with `go install` or building from source.
- PostgreSQL: a complete client installation containing `pg_dump`,
  `pg_restore`, and `psql` in the same directory. DBSnap CLI scans every `PATH`
  entry, configured directories, and common installation locations. Docker can
  provide a missing PostgreSQL client major automatically.
- MySQL/MariaDB: `mariadb-dump` or `mysqldump`, plus `mariadb` or `mysql`.
- Optional: 1Password CLI (`op`) when a profile uses an `op://` reference.

DBSnap CLI never installs host database clients or the 1Password CLI automatically.
In `auto` or `docker` mode, Docker may pull the configured PostgreSQL image on
first use. Run `dbs doctor` after installing the required tools.

## Installation

### Go install

```bash
go install github.com/LuisFWS/dbsnap-cli/cmd/dbs@latest
```

Ensure the Go binary directory is in your `PATH`:

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

Add that line to `~/.zshrc` if needed, then verify the installation:

```bash
dbs --version
dbs doctor
```

### Build from source

```bash
git clone https://github.com/LuisFWS/dbsnap-cli.git
cd dbsnap-cli
go test ./...
go build -o dbs ./cmd/dbs
./dbs --help
```

## Quick start

### 1. Initialize a Laravel or Prisma project

From the project or one of its nested directories:

```bash
cd ~/Projects/my-app
dbs init
```

DBSnap CLI detects Laravel from `artisan` and Prisma from `prisma/schema.prisma` or
`prisma.config.*`. It also supports project roots identified by `.env`,
`composer.json`, or `package.json`.

`dbs init` creates or updates:

- `.dbsync.yml` in the project, initially without secrets;
- `~/.config/dbs/config.yml`, private with mode `0600`;
- the global project entry that maps the project ID to its directory.

### 2. Add a remote connection profile

Create the profile directly from the terminal:

```bash
dbs connections add production
dbs connections list
dbs connections test production
```

`add` asks for a PostgreSQL, MySQL, or MariaDB URL, or an `op://` reference.
The value is not echoed while typing. By default it is stored in the private
global configuration under the current project. The version-controlled
`.dbsync.yml` accepts only `op://` references through `--scope project`; direct
URLs remain in the global file. The first project profile becomes the default
source.

Configure the snapshot directory if the default is not suitable:

```bash
dbs config set snapshots-dir ~/BACKUPS_DB
```

The resulting `~/.config/dbs/config.yml` is equivalent to:

```yaml
storage:
  snapshots_dir: ~/BACKUPS_DB

projects:
  my-app:
    directory: ~/Projects/my-app
    default_source: production
    connections:
      production:
        url: "op://Private/My App Production/database_url"
    local:
      resolver: auto
```

A profile may contain a direct URL instead:

```yaml
projects:
  my-app:
    connections:
      staging:
        url: "postgresql://user:password@db.example.com:5432/app"
```

Percent-encode reserved characters in usernames and passwords. Prefer
1Password references for remote credentials.

When a database is reachable only through SSH, add the SSH server or an alias
from `~/.ssh/config`:

```bash
dbs connections add production --ssh-host my-ssh-alias
# Or specify the login and identity explicitly:
dbs connections add staging --ssh-host bastion.example.com --ssh-user deploy --ssh-key ~/.ssh/id_ed25519
```

Enter the database URL using its host and port as seen from the SSH server
(for example, `127.0.0.1:5432` for PostgreSQL on that server). OpenSSH uses your
key or agent, including 1Password. Snapshot, pull, and remote restore manage
the tunnel automatically. See [SSH configuration](docs/configuration.md#ssh-tunnels).

For a database running in Docker without a published port, such as in Dokploy,
use its internal connection URL and add `--ssh-docker`. See
[Docker and Dokploy databases](docs/configuration.md#docker-and-dokploy-databases).

### 3. Configure the local database

Laravel uses the standard variables from the selected root `.env`:

```dotenv
DB_CONNECTION=pgsql
DB_HOST=127.0.0.1
DB_PORT=5432
DB_DATABASE=my_app
DB_USERNAME=my_app
DB_PASSWORD=local-password
```

Prisma uses `DATABASE_URL`:

```dotenv
DATABASE_URL="postgresql://my_app:local-password@127.0.0.1:5432/my_app"
```

DBSnap CLI parses `.env` but never executes PHP, JavaScript, or TypeScript to resolve
configuration.

### 4. Validate the setup

```bash
dbs doctor
dbs connections list
dbs connections test production
dbs config show
```

`connections list` never resolves 1Password references. `connections test`
resolves and validates the selected URL but does not open a database
connection. Neither command prints passwords or resolved 1Password values.

### 5. Pull the default remote database into the local project

```bash
dbs pull
```

The command first resolves the local database configuration and verifies a live
connection to that database using its configured credentials. If the check fails,
it stops before resolving remote credentials, opening SSH, or downloading a snapshot.
It then uses the project's `default_source`, creates and validates a snapshot,
preserves it in the snapshot store, displays the plan, and asks before restoring
the detected local database.

To choose another profile or confirm only the local restore non-interactively:

```bash
dbs pull staging
dbs pull staging --yes
dbs pull staging --delete-after-restore
```

## Common workflows

Create a read-only snapshot of the database currently detected from Laravel or
Prisma before making a risky local change:

```bash
dbs snapshot --local
```

Create a snapshot using the current project's default saved connection:

```bash
dbs snapshot
```

Choose another profile in the same project, or select a project when outside
its directory:

```bash
dbs snapshot staging
dbs snapshot --project my-app
```

Restore a snapshot to the detected local database:

```bash
dbs restore 20260722-123000-my_app.dump
dbs restore /absolute/path/to/snapshot.dump --yes
dbs restore /absolute/path/to/snapshot.dump --delete-after-restore
```

Restore to a remote profile:

```bash
dbs restore /absolute/path/to/snapshot.dump --to staging
```

Remote restore is intentionally difficult to automate. It always requires
`--to`, an interactive confirmation, and the exact typed destination database
name. `--yes` never bypasses those remote gates.

Move a snapshot and its metadata to the macOS Trash:

```bash
dbs delete /absolute/path/to/snapshot.dump
```

Run `dbs` without arguments to open the interactive menu.

When the detected project has not been initialized, `Configure current project`
is the first action. After initialization, the normal order is Snapshots,
Synchronize, Connections, Switch project, Configure, and Diagnostics. A saved
connection is not required to snapshot the detected local database. Snapshots
opens List, Create, destination-specific Restore actions, and Delete.

Restore destinations are separate submenu actions. `Restore to current local
database` appears only when the active project has a detected local database;
`Restore to saved connection` appears only when that project has saved
connections. DBSnap CLI never mixes local and saved destinations in the same prompt.

When DBSnap CLI starts inside a configured project, that project becomes active
automatically. The menu header shows its directory, default saved connection,
saved connection names, detected local database, and snapshot count. Snapshot
and connection actions use the active project directly instead of asking for a
project on every operation.

The complete project summary is shown only on the first menu opening. After an
action or submenu returns, DBSnap CLI shows only the active project name. Main actions
remain inside a bordered block so they are visually separated from command
results and status messages.

When creating a snapshot, the detected local database appears first, followed
by every saved connection related to the project. Saved connections can
represent production, staging, shared development, legacy, or any other
database; they are not restricted to production.

Use `Switch project` to work with another configured project during the same
interactive session. The active project appears first, the project associated
with the current directory appears next, and other projects follow. Direct
commands select the same context with `--project <project>`.

The menu returns after each action. Before executing an action, it prints the
equivalent non-interactive command:

```text
Equivalent direct command
  $ dbs snapshot production --project my-app
```

Connection URLs and passwords are never included in that command.

Interactive actions end with a visually distinct status such as
`✓ Snapshot created` or `✗ connection unavailable`, making it clear what
changed before the main menu is shown again.

Snapshot lists use a dedicated result screen with the creation time in the
local timezone, database, driver, source, human-readable size, abbreviated file
path, and exact restore command. After a completed interactive action, DBSnap CLI can
repeat that action, return to its previous submenu, return to the main menu, or
exit. Lists and restore/delete selectors always place the newest snapshot first.
Interactive restores also ask whether to keep the snapshot or move it to the
macOS Trash after a successful restore. The Snapshots menu can also move every
snapshot belonging to the active project to the Trash or open the configured
backup directory in Finder.

Primary submenus end with `← Back to main menu`. Selectors inside a workflow use
`← Back`, making the destination explicit instead of relying on an undocumented
keyboard shortcut.

In interactive selectors, the left arrow or Escape returns one level. For
example, pressing left while selecting a snapshot source returns to the
Snapshots submenu; pressing it from the Snapshots submenu returns to the main
menu. The shortcut is displayed below each selector.

After an interactive action, the equivalent direct-command block lists the
available flags and the matching `--help` command. Command help includes
copyable examples for the main workflows.

## Command list

| Command | Purpose |
| --- | --- |
| `dbs` | Open the complete interactive menu and show equivalent direct commands. |
| `dbs init` | Detect and register the current supported project. |
| `dbs pull [profile]` | Snapshot a remote profile and restore it locally. |
| `dbs pull [profile] --yes` | Skip only the local restore confirmation. |
| `dbs pull [profile] --delete-after-restore` | Move the generated snapshot to the Trash after a successful local restore. |
| `dbs pull [profile] --delete-local-backup-after-restore` | Move the temporary local safety backup to the Trash after a successful restore. |
| `dbs snapshot --local` | Snapshot the database detected from the current Laravel or Prisma project. |
| `dbs snapshot [profile]` | Snapshot the current project's default or selected profile. |
| `dbs snapshot --project <project>` | Snapshot a project default from any directory. |
| `dbs restore <snapshot>` | Restore a snapshot to the detected local database. |
| `dbs restore <snapshot> --yes` | Skip only the local restore confirmation. |
| `dbs restore <snapshot> --delete-after-restore` | Move the restored snapshot to the Trash after success. |
| `dbs restore <snapshot> --to <profile>` | Restore to a remote profile in the current project with reinforced confirmation. |
| `dbs list [--project <project>]` | List snapshots for the current or explicit project. |
| `dbs delete <snapshot> [--project <project>]` | Move a snapshot and its metadata to the Trash. |
| `dbs delete --all --project <project> --yes` | Move every snapshot belonging to the explicit project to the Trash. |
| `dbs run <name>` | Run a custom command configured in the current project's `.dbsync.yml`. |
| `dbs run <name> --yes` | Run the configured project command without confirmation. |
| `dbs commands add <name> --scope <project\|project-global\|global>` | Add a custom command through a prompt. |
| `dbs commands remove <name> --scope <project\|project-global\|global>` | Remove a custom command after confirmation. |
| `dbs connections` | List profiles grouped by project; alias for `dbs connections list`. |
| `dbs connections list [--project <project>]` | List project profiles without resolving 1Password references. |
| `dbs connections add <name> [--project <project>] [--scope <project\|project-global>]` | Add a project profile through a private prompt. |
| `dbs connections edit <name> [--project <project>] [--scope <project\|project-global>]` | Replace a stored project profile value through a private prompt. |
| `dbs connections remove <name> [--project <project>] [--scope <project\|project-global>]` | Remove a stored project profile after confirmation. |
| `dbs connections test <name> [--project <project>]` | Resolve and validate one project profile without connecting to its database. |
| `dbs config show` | Show effective configuration without connection URLs. |
| `dbs config set snapshots-dir <dir>` | Set the global snapshot directory. |
| `dbs config set postgres-tools-mode <auto\|docker\|host>` | Select automatic, Docker-only, or host-only PostgreSQL tools. |
| `dbs config set postgres-docker-image <image>` | Set the Docker image pattern; `{major}` is replaced by the required major. |
| `dbs config set postgres-bin-dirs <dirs>` | Prioritize PostgreSQL client directories, separated by the operating-system path-list separator. |
| `dbs config set project-snapshots-dir <dir>` | Set the current project's snapshot directory. |
| `dbs config set default-source <profile> [--project <project>]` | Set a project's default remote source. |
| `dbs config set local-resolver auto` | Use automatic local database detection. |
| `dbs config set local-url-var <name>` | Set the local database URL environment-variable name. |
| `dbs config set local-driver-var <name>` | Set the local database driver environment-variable name. |
| `dbs doctor` | Check native clients, 1Password CLI, configuration, and profiles. |
| `dbs completion <shell>` | Generate completion for Bash, Zsh, Fish, or PowerShell. |
| `dbs --version` | Display the installed version. |
| `dbs help [command]` | Display general or command-specific help. |
| `dbs <command> --help` | Display command-specific help and flags. |

See the complete [command reference](docs/commands.md).

## Configuration precedence

For local database resolution, DBSnap CLI applies:

1. the explicit project `.dbsync.yml` local configuration;
2. the matching global project configuration;
3. Laravel or Prisma autodetection.

The project configuration may override the project ID, snapshot directory,
local environment-variable names, and named connections using only `op://`
references. Project connections override matching definitions from
`projects.<project>.connections` in the global file. Direct URLs are accepted
only in the private global file. There is no connection scope shared by every
project. Unknown fields are rejected.

Custom commands are merged by name in three levels: top-level global commands,
private `projects.<project>.commands` in the global file, then `.dbsync.yml`.
Each lower level overrides the matching name above it.

See [configuration](docs/configuration.md) for every supported field and
example.

## Snapshots

Snapshots default to `~/BACKUPS_DB`, or the effective `snapshots_dir`.
They are grouped by project or profile and named approximately:

```text
<YYYYMMDD-HHMMSS>--<project>--<connection>--<database>.dump
<YYYYMMDD-HHMMSS>--<project>--<connection>--<database>.sql
```

Local snapshots use `local` as the connection name. The explicit separators
make the project, source connection, and database identifiable from the
filename alone.

Each snapshot has an adjacent `.meta.json` file containing non-secret metadata,
size, source server version, dump client version and path, dump format, and
SHA-256 checksum. DBSnap CLI validates the checksum again before restore.

## Safety

- Remote snapshots are read-only.
- Before PostgreSQL dump or restore, DBSnap CLI reads the server version. Dumps use a
  client matching the source server; restores with version metadata use a
  client matching the tool that created the archive. Legacy snapshots without
  that metadata warn and use the newest available client, with PostgreSQL 18 as
  the Docker baseline. A missing host toolchain falls back to
  `postgres:<major>-alpine` when Docker is available.
- A PostgreSQL restore from a newer source into an older local server shows a
  compatibility warning but can proceed. Before replacing the local database,
  DBSnap CLI creates a safety snapshot with tools matching the local server. A failed
  restore automatically recreates the previous local database with the tools
  matching that safety snapshot.
- Local restores require confirmation unless `--yes` is used.
- MySQL/MariaDB restores drop and recreate the destination database before
  importing the validated snapshot.
- Local PostgreSQL restores drop and recreate only the detected destination
  database, then import the validated snapshot in a single transaction without
  `--clean`.
- Remote PostgreSQL restores retain `--clean --if-exists`, stop on the first
  error, and run in a single transaction to prevent partial application.
- Remote restores cannot bypass reinforced confirmation.
- Passwords are passed only through the child process environment.
- Docker containers receive the database password through their environment
  and access to the relevant snapshot directory. Use only trusted PostgreSQL
  images; restore mounts are read-only.
- DBSnap CLI does not intentionally print or store full URLs, passwords, tokens, or
  resolved 1Password values. Database-client output is shown to the user, so
  only trusted host clients and Docker images should be used.

Read the full [security model](docs/security.md) before using remote restore.

## Scope

This release supports macOS, PostgreSQL, MySQL, MariaDB, Laravel, and Prisma.
DBSnap CLI creates logical snapshots; it does not replace physical backups, WAL/PITR,
server retention, or managed backup services.

## Development

```bash
gofmt -w .
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/dbs
```

Releases target `darwin/arm64` and `darwin/amd64` through GoReleaser.
