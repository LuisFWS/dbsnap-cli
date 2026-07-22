# Command reference

All commands support `-h` or `--help`. Errors never intentionally include a
complete connection URL, password, token, or resolved 1Password value.

## `dbs`

```bash
dbs
```

Opens the interactive menu when stdin is a terminal. The menu contains:

1. Synchronize remote to local.
2. Create snapshot.
3. Restore snapshot.
4. List snapshots.
5. View connections.
6. Configure project.
7. Run diagnostics.

The same safety policies are used by the menu and direct commands.

## `dbs init`

```bash
dbs init
```

Detects the current Laravel or Prisma project, writes a no-secret
`.dbsync.yml`, and creates or updates the matching global project entry.

## `dbs pull`

```bash
dbs pull [profile]
dbs pull [profile] --yes
```

Creates a remote snapshot and then restores it to the detected local database.
When `profile` is omitted, DBS uses the project's `default_source`.

`--yes` skips only the local restore confirmation. The dump must still succeed,
be non-empty, and be stored with valid metadata before the local database is
changed.

## `dbs snapshot`

```bash
dbs snapshot <profile>
```

Creates a read-only snapshot from an explicit global profile. It works inside
or outside a project.

## `dbs restore`

Local destination:

```bash
dbs restore <snapshot>
dbs restore <snapshot> --yes
```

Remote destination:

```bash
dbs restore <snapshot> --to <profile>
```

`snapshot` may be an absolute path, a relative path to an existing file, an
exact stored filename, or a unique stored filename without its extension. An
ambiguous short name is rejected.

Local restore requires confirmation unless `--yes` is present. Remote restore
always requires all of the following:

1. explicit `--to <profile>`;
2. interactive confirmation;
3. typing the exact destination database name.

Passing `--yes` does not bypass remote confirmation.

## `dbs list`

```bash
dbs list
```

Lists snapshot time, driver, path, and size from the effective snapshot store.

## `dbs connections`

```bash
dbs connections
dbs connections list
```

Both forms list global profiles. Direct URLs are parsed and displayed with the
normalized driver, masked host, and database. An `op://` value is displayed
only as a 1Password reference and is never resolved by this command.

### Add or edit a profile

```bash
dbs connections add <name>
dbs connections edit <name>
```

DBS prompts for a supported database URL or an `op://vault/item/field`
reference. The value is not echoed in an interactive terminal, so it does not
need to be supplied as a command-line argument. Direct URLs are validated
before being saved.

### Remove a profile

```bash
dbs connections remove <name>
dbs connections remove <name> --yes
```

Removal asks for confirmation. `--yes` skips only that confirmation.

### Validate a profile

```bash
dbs connections test <name>
```

Resolves a 1Password reference when present and validates the resulting URL.
It does not connect to the database or execute a query.

## `dbs config show`

```bash
dbs config show
```

Shows the effective global path, snapshot directory, project ID, default
source, connection names, and project names. URLs and credentials are omitted.

## `dbs config set`

```bash
dbs config set snapshots-dir <directory>
dbs config set project-snapshots-dir <directory>
dbs config set default-source <profile>
```

- `snapshots-dir` updates the private global configuration.
- `project-snapshots-dir` updates `.dbsync.yml` for the detected project.
- `default-source` associates an existing global profile with the detected
  project.

## `dbs doctor`

```bash
dbs doctor
```

Checks:

- `pg_dump`, `pg_restore`, and `psql`;
- `mariadb-dump` or `mysqldump`;
- `mariadb` or `mysql`;
- the optional `op` executable;
- global configuration availability and mode `0600`;
- whether configured profiles can be resolved and parsed safely.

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
