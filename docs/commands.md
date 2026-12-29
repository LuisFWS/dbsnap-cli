# Command reference

All commands support `-h` or `--help`. Errors never intentionally include a
complete connection URL, password, token, or resolved 1Password value.

## `dbs`

```bash
dbs
```

When the current project is not initialized, the first action is
`Configure current project`. Otherwise, the main menu contains:

1. Snapshots: List, Create, Restore locally, Restore to a saved connection, or Delete.
2. Synchronize remote to local.
3. Commands.
4. Connections.
5. Switch project.
6. Configure.
7. Run diagnostics.

Inside a configured directory, DBSnap CLI selects that project automatically and
shows its directory, default saved connection, saved connection names, local
database, and snapshot count in the menu header. Snapshot, connection, and
project-default actions use this active project without opening another project
selector.

The complete summary appears only when the interactive session opens. On later
returns to the main menu, only the active project name is shown. The main action
list uses its own bordered block to distinguish navigation from previous
results.

`Switch project` changes the active project for the interactive session. The
selector places the active project first, the current directory project next,
and then lists the other configured projects. A project without a directory can
also be created there. Direct commands select a project with `--project`.

Connections and configuration open nested menus. After each completed action,
DBSnap CLI offers contextual choices to repeat the action, return to its previous
submenu, return to the main menu, or exit. Before executing an action, it prints
the equivalent direct command without connection URLs or passwords.

The Configuration menu opens either the current project's `.dbsync.yml` or the
private global configuration file in the configured editor (Visual Studio Code
by default) and waits for the editor to close. Settings are ordered and labeled by Project, Global, and
PostgreSQL scope.

The interactive interface uses distinct visual states for context, equivalent
commands, successful changes, informational results, and errors. Each
equivalent-command block also lists the command's available flags and its
`--help` invocation. Command help includes practical examples.

The same safety policies are used by the menu and direct commands.

Local and saved-connection restores are separate snapshot submenu actions. Each
option appears only when its destination is available, and the workflow does
not ask the user to mix destination types in a shared selector.

Interactive selectors support `←` and `Esc` to return exactly one level. The
visible `← Back` option performs the same action. `← Back to main menu` remains
an explicit shortcut to the root menu.

## `dbs init`

```bash
dbs init
```

Detects the current Laravel, Prisma, or package-based project, writes a
no-secret `.dbsync.yml`, and creates or updates the matching global project
entry.

## `dbs pull`

```bash
dbs pull [profile]
dbs pull [profile] --yes
dbs pull [profile] --delete-after-restore
dbs pull [profile] --delete-local-backup-after-restore
```

Creates a remote snapshot and then restores it to the detected local database.
When `profile` is omitted, DBSnap CLI uses the project's `default_source`.

The local database is checked first. If it is stopped or its credentials fail,
the command ends before reading remote credentials or opening SSH.

`--yes` skips only the local restore confirmation. The dump must still succeed,
be non-empty, and be stored with valid metadata before the local database is
changed.

`--delete-after-restore` moves the generated snapshot and its metadata to the
macOS Trash only after the local restore succeeds. Without the flag, the
snapshot remains in the snapshot store. The interactive workflow asks which
behavior to use before starting the restore.

`--delete-local-backup-after-restore` moves the temporary `local-before-restore`
snapshot and its metadata to the Trash after the restore succeeds. Combine both
deletion flags to retain neither generated backup in the snapshot store.

## `dbs snapshot`

```bash
dbs snapshot --local
dbs snapshot [profile]
dbs snapshot --project <project>
```

`--local` creates a read-only snapshot from the database detected in the
current Laravel or Prisma project. It reads the existing `.env` configuration
and does not require duplicating the local database as a saved connection.

Without `--local`, DBSnap CLI creates a snapshot from a saved project connection. When
`profile` is omitted, DBSnap CLI uses that project's `default_source`. Inside a
configured directory, the project is inferred. Outside it, pass `--project`.

The interactive source selector places the detected local database first and
then lists every saved connection belonging to the active project. Saved
connections may represent production, staging, development, legacy, or any
other related database.

## `dbs restore`

Local destination:

```bash
dbs restore <snapshot>
dbs restore <snapshot> --yes
dbs restore <snapshot> --delete-after-restore
```

Remote destination:

```bash
dbs restore <snapshot> --to <profile>
dbs restore <snapshot> --to <profile> --project <project>
```

`snapshot` may be an absolute path, a relative path to an existing file, an
exact stored filename, or a unique stored filename without its extension. An
ambiguous short name is rejected.

Local restore requires confirmation unless `--yes` is present. For PostgreSQL,
DBSnap CLI then closes connections to the detected local database, drops and recreates
only that database, and restores the snapshot in a single transaction without
`--clean`. A restore failure rolls back archive changes rather than leaving a
partially applied restore. Stop the local application and background workers
before confirming so they cannot reconnect during database recreation.

Remote restore always requires all of the following:

1. explicit `--to <profile>`;
2. interactive confirmation;
3. typing the exact destination database name.

Passing `--yes` does not bypass remote confirmation.

`--delete-after-restore` is valid for local and explicit remote destinations.
It moves the snapshot and metadata to the macOS Trash only after the restore
succeeds. Interactive restores ask whether to keep the snapshot or move it to
the Trash before executing the restore.

The remote profile belongs to the current project. Pass `--project` when the
command is executed outside that project's directory.

## `dbs list`

```bash
dbs list
dbs list --project <project>
```

Lists snapshot time, driver, path, and size for the current project. Pass
`--project` to select another configured project. Outside a project and without
the flag, it lists the global snapshot store.

Each snapshot is displayed as a separate block with its database, source,
human-readable size, abbreviated path, and exact restore command. Dates are
shown in the computer's local timezone. Filenames include timestamp, project,
source connection, and database, separated by `--`; local snapshots use
`local` as their source connection. After an interactive list or completed
operation, the user can repeat the action, return to the previous submenu,
return to the main menu, or exit; the direct command exits normally after
printing.

Snapshot lists and snapshot selectors used by restore or delete are ordered
from newest to oldest.

## `dbs delete`

```bash
dbs delete <snapshot>
dbs delete <snapshot> --project <project>
dbs delete <snapshot> --yes
dbs delete --all --project <project> --yes
```

Validates the snapshot and moves both the dump and its `.meta.json` file to
`~/.Trash/dbs`. Confirmation is required unless `--yes` is supplied. Bulk
deletion requires `--project` so its scope is always explicit.

## `dbs open`

```bash
dbs open config
dbs open config --app zed
dbs open config --app cursor
dbs open database
dbs open database --connection staging
dbs open database --app dbx
dbs open database --name "MX2 local"
```

Global application preferences:

```yaml
apps:
  config: vscode
  database: dbx
```

Missing preferences default to `vscode` and `dbx`. `--app` overrides the app
for one invocation without changing the saved preference. Config editors support
`vscode` (`code --wait`), `cursor` (`cursor --wait`), and `zed` (`zed --wait`);
the editor command must be installed in PATH. Interactive config editing uses
the same preference for global and project files. `dbs config open` remains
available as an alias and also accepts `--app`.
An explicit editor opens even when the global YAML is invalid. Without `--app`,
an unreadable or invalid configuration falls back to VS Code so the file can
be repaired; DBS does not rewrite the configuration during this fallback.

`dbs open database` opens the detected local project database, regardless of
`default_source`. Use `--connection` to select a saved project connection,
including 1Password references. Only DBX is supported initially; unknown apps
fail before launching. On macOS, DBS launches the registered `dbx://` protocol
with encoded connection fields and a temporary connection removed after
disconnecting. The password is never included in the connection link; enter
it directly in DBX if requested. A valid `sslmode` setting such as
`sslmode=require` is preserved. Other URL options can contain credentials and
are not forwarded; configure any additional options directly in DBX when
prompted by DBS. Invalid or duplicate `sslmode` settings stop the launch.
No shell command or exported connection variables are involved. Credentials
are omitted from DBS output, launch errors, and launch arguments.
DBX Desktop must be installed and opened once to
register its protocol. When DBX is closed, DBS supplies the connection link as
startup arguments, which DBX queues until its frontend is ready. When already
running, DBS delivers the normal deep link. The default display name is
`project · local/profile · database`; override it with `--name`.

The database parameter selects the initial database; it does not hide other
accessible databases. DBX's visible-database filter is configured separately
inside DBX and is not supported by its connection deep links.

Set a persistent app preference with:

```bash
dbs config set config-app zed
dbs config set database-app dbx
```

## `dbs run`

```bash
dbs run <name>
dbs run <name> --yes
```

Runs the effective project command in the directory containing `.dbsync.yml`.
Top-level global commands are inherited by every project. Commands under
`projects.<project>.commands` in the global file override them privately for
one project, and `.dbsync.yml` provides the final versionable override. DBSnap
CLI shows the command name, source, and exact shell command, then asks for confirmation unless
`--yes` is supplied. Command names accept only lowercase letters, numbers,
hyphens, and underscores. The interactive Commands menu exposes all three
storage scopes during creation and removal.

Manage definitions directly without placing the shell command in shell history:

```bash
dbs commands add sync --scope project
dbs commands remove sync --scope project --yes
```

`commands add` prompts for the shell command. Valid scopes are `project`,
`project-global`, and `global`.

## `dbs connections`

```bash
dbs connections
dbs connections list
```

Both forms list profiles grouped by project, including project ID, connection
name, normalized driver, masked host, database, and default status. Use
`--project <project>` to filter the table. An `op://` value is displayed only
as a 1Password reference and is never resolved by this command.
The transport column identifies direct connections and SSH tunnels.
In an interactive terminal, `dbs connections` opens the menu. Passing
`--project <project>` explicitly keeps the direct, project-filtered listing.

### Add or edit a profile

```bash
dbs connections add <name>
dbs connections edit <name>
dbs connections add <name> --project <project>
dbs connections add <name> --scope project
dbs connections add <name> --ssh-host <host-or-alias> [--ssh-user <user>] [--ssh-port <port>] [--ssh-key <path>] [--ssh-internal-host <database-host>] [--ssh-docker]
dbs connections edit <name> --no-ssh
```

DBSnap CLI prompts for a supported database URL or an `op://vault/item/field`
reference. The value is not echoed in an interactive terminal, so it does not
need to be supplied as a command-line argument. Direct URLs are validated
before being saved. The current project is inferred from the directory. Pass
`--project` outside a project; a new project entry without a directory is
created when necessary. The default `project-global` scope stores the profile
under `projects.<project>.connections` in the private global file. Use
`--scope project` inside the current project to store an `op://` reference in
`.dbsync.yml`; direct URLs are rejected in that scope. Project-file definitions
override matching global-project definitions. The first project connection
becomes its default source.

`--ssh-host` enables an OpenSSH tunnel using a key or SSH agent, including
1Password. The database URL must point to the database as seen from the SSH
server. Omitted SSH user, port, and identity use OpenSSH defaults and
`~/.ssh/config`. SSH flags replace the existing SSH settings; an edit without
SSH flags preserves them. `--no-ssh` removes tunneling. The interactive add/edit
menu also offers these transport settings. See [SSH tunnels](configuration.md#ssh-tunnels).
`--ssh-docker` finds a database running in Docker on the SSH server, such as in
Dokploy, by its service or container name. See
[Docker and Dokploy databases](configuration.md#docker-and-dokploy-databases).
At the edit prompt, an empty URL keeps the existing value, allowing SSH settings
to change without re-entering database credentials.

Snapshots, pulls, and remote restores close the tunnel when finished.
`dbs open database --connection <name>` keeps it open in an interactive terminal
until Enter is pressed; keep that terminal open while using the connection in DBX.

### Remove a profile

```bash
dbs connections remove <name>
dbs connections remove <name> --yes
dbs connections remove <name> --scope project
```

Removal asks for confirmation. `--yes` skips only that confirmation.

### Validate a profile

```bash
dbs connections test <name>
```

Resolves a 1Password reference when present and validates the resulting URL.
It does not connect to the database or execute a query.
For SSH profiles, it also validates the SSH configuration without opening a tunnel.

## `dbs config show`

```bash
dbs config show
```

Shows the effective global path, snapshot directory, project ID, default
source, connection names, and project names. URLs and credentials are omitted.

## `dbs config set`

```bash
dbs config set snapshots-dir <directory>
dbs config set postgres-tools-mode <auto|docker|host>
dbs config set postgres-docker-image <image-or-pattern>
dbs config set postgres-bin-dirs <directory-list>
dbs config set project-snapshots-dir <directory>
dbs config set default-source <profile>
dbs config set default-source <profile> --project <project>
dbs config set local-resolver auto
dbs config set local-url-var <environment-variable>
dbs config set local-driver-var <environment-variable>
```

- `snapshots-dir` updates the private global configuration.
- `postgres-tools-mode` selects automatic host/Docker fallback, Docker only, or
  host only.
- `postgres-docker-image` configures the image pattern. `{major}` is replaced
  with the PostgreSQL major required for the dump or archive. Use only trusted
  images because the container receives the database password and snapshot
  directory access.
- `postgres-bin-dirs` stores prioritized complete PostgreSQL client
  directories. Separate multiple directories with `:` on macOS/Linux or `;`
  on Windows.
- `project-snapshots-dir` updates `.dbsync.yml` for the detected project.
- `default-source` selects an existing profile in the detected or explicit
  project. It also migrates a matching profile from the legacy top-level
  configuration when necessary.
- `local-resolver`, `local-url-var`, and `local-driver-var` update the safe,
  versionable local resolution settings in `.dbsync.yml`.

## `dbs doctor`

```bash
dbs doctor
```

Checks:

- `pg_dump`, `pg_restore`, and `psql`;
- all complete PostgreSQL installations discovered through configuration,
  `PATH`, and common operating-system locations, including their versions and
  directories;
- `mariadb-dump` or `mysqldump`;
- `mariadb` or `mysql`;
- the optional `op` executable;
- global configuration availability and mode `0600`;
- whether configured profiles can be resolved and parsed safely.

The diagnostic does not connect to configured databases. During an explicitly
requested PostgreSQL snapshot or restore, DBSnap CLI performs a read-only version
preflight and prints the selected host toolchain or Docker image. Restore uses
the archive's recorded `pg_dump` major even when the local destination is
older. A legacy snapshot without version metadata warns and uses the newest
available client, with PostgreSQL 18 as the Docker baseline.

Before a local restore, DBSnap CLI creates a `local-before-restore` safety snapshot.
That snapshot uses tools matching the destination server, independently from
the tools selected for the requested archive. If the requested restore fails
after database recreation, DBSnap CLI automatically recreates the local database from
the safety snapshot. The safety snapshot is preserved for manual recovery and
later cleanup. After a successful interactive synchronization, the next-step
menu offers to move this temporary local backup to the macOS Trash.

The interactive Snapshots menu can move all snapshots belonging to the active
project to the Trash and open the configured snapshot directory in Finder.

## `dbs completion`

```bash
dbs completion bash
dbs completion zsh
dbs completion fish
dbs completion powershell
```

Prints a shell completion script. Follow the instructions included in the
generated output or the shell-specific help:

```bash
dbs completion zsh --help
```

## Global flags

```bash
dbs --version
dbs --help
dbs help [command]
dbs <command> --help
```
