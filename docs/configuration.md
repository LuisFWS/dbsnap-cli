# Configuration

DBSnap CLI has a private global configuration and an optional project
configuration. Direct connection URLs belong in the private global file;
version-controlled `.dbsync.yml` accepts only `op://` connection references.

## Global file

DBSnap CLI uses:

1. `$XDG_CONFIG_HOME/dbs/config.yml` when `XDG_CONFIG_HOME` is set;
2. `~/.config/dbs/config.yml` otherwise.

The CLI writes this file with mode `0600` and creates its directory with mode
`0700` when the directory does not exist.

Manage its common settings without editing YAML:

```bash
dbs connections add production
dbs connections add staging --scope project
dbs connections list
dbs connections edit production
dbs connections test production
dbs connections remove production

dbs config set snapshots-dir ~/BACKUPS_DB
dbs config set postgres-tools-mode auto
dbs config set postgres-docker-image "postgres:{major}-alpine"
dbs config set postgres-bin-dirs "/opt/homebrew/bin:/path/to/postgresql/17/bin"
dbs config set default-source production
dbs config set local-resolver auto
dbs config set local-url-var DATABASE_URL
dbs config set local-driver-var DB_CONNECTION
```

The add and edit prompts do not echo the connection value in an interactive
terminal. The value therefore does not need to appear in shell arguments or
shell history. Manual YAML editing remains supported.

Running `dbs` without arguments exposes these settings through the guided
configuration menu. Each selected action also displays its equivalent direct
command.

```yaml
storage:
  snapshots_dir: ~/BACKUPS_DB

commands:
  test: npm test

clients:
  postgres:
    mode: auto
    docker_image: "postgres:{major}-alpine"
    bin_dirs:
      - /opt/homebrew/bin
      - /path/to/postgresql/17/bin

projects:
  my-app:
    directory: ~/Projects/my-app
    default_source: production
    commands:
      run-dev: pnpm dev
    connections:
      production:
        url: "op://Private/My App Production/database_url"
      staging:
        url: "postgresql://user:password@db.example.com:5432/app"
    local:
      resolver: auto
```

### `storage`

| Field | Required | Meaning |
| --- | --- | --- |
| `snapshots_dir` | No | Default snapshot root. Falls back to `~/BACKUPS_DB`. |

### `clients.postgres`

| Field | Required | Meaning |
| --- | --- | --- |
| `mode` | No | `auto` (default), `docker`, or `host`. Auto prefers a compatible complete host toolchain and falls back to Docker. |
| `docker_image` | No | Image or image pattern used in Docker mode. `{major}` is replaced with the dump/server major; default `postgres:{major}-alpine`. |
| `bin_dirs` | No | PostgreSQL client directories to inspect before `PATH` and common installation locations. Each complete directory must contain `pg_dump`, `pg_restore`, and `psql`. |

Automatic discovery remains enabled when `bin_dirs` is configured. The listed
directories define priority when more than one installation has the required
major version. DBSnap CLI does not modify `PATH`. Docker images may be pulled by Docker
on first use when the required image is not available locally.

Use only images you trust. A PostgreSQL container receives the database
password through its environment and access to the snapshot directory. Restore
mounts that directory read-only; dump operations require write access. In a
Docker-only environment, DBSnap CLI uses PostgreSQL 18 for the initial read-only server
version probe, then selects the exact required major for the dump or restore.

### Global and private project `commands`

Global commands are available in every detected project and run from the
directory containing that project's `.dbsync.yml`. Their names follow
`^[a-z0-9_-]+$`. The private global file supports two scopes:

- top-level `commands`: available to every project;
- `projects.<project>.commands`: available only to that project.

Commands in `.dbsync.yml` provide the final, versionable override.

### Project `connections`

Connections belong to a project. Each connection map key is a profile name
accepted by `pull`, `snapshot`, and `restore --to` while that project is
selected. Different projects may each have a profile named `production`.

| Field | Required | Meaning |
| --- | --- | --- |
| `url` | Yes | PostgreSQL, MySQL, or MariaDB URL, or an `op://` reference whose resolved value is a URL. |

Accepted schemes are `postgres`, `postgresql`, `mysql`, and `mariadb`. A URL
must include a host and database. Reserved characters in credentials must be
percent-encoded.

For 1Password, store the complete database URL in a field and reference it:

```yaml
projects:
  my-app:
    connections:
      production:
        url: "op://Private/My App Production/database_url"
```

Verify the reference independently if necessary:

```bash
op read "op://Private/My App Production/database_url"
```

Do not paste resolved secrets into logs or issues. Direct credentials are not
accepted in `.dbsync.yml`.

### `projects`

| Field | Required | Meaning |
| --- | --- | --- |
| `directory` | No | Project or monorepo directory associated with the ID. |
| `default_source` | No | Profile used by `dbs pull` or `dbs snapshot` when no profile is supplied. |
| `connections` | No | Private named connection profiles belonging to this project, such as production, staging, development, or legacy databases. |
| `local` | No | Local resolver configuration. `auto` shorthand or a mapping is accepted. |

Both forms below are valid:

```yaml
local: auto
```

```yaml
local:
  resolver: auto
  url_var: DATABASE_URL
  driver_var: DB_CONNECTION
```

## Project file

The project file is `.dbsync.yml` and is intended for version control:

```yaml
project: my-app
local:
  resolver: auto
snapshots_dir: ~/BACKUPS_DB/my-app
commands:
  run-dev: npm run dev
  test: npm test
connections:
  staging:
    url: "op://Private/My App Staging/database_url"
```

Set its snapshot directory from the detected project:

```bash
dbs config set project-snapshots-dir ~/BACKUPS_DB/my-app
```

| Field | Required | Meaning |
| --- | --- | --- |
| `project` | No | Global project ID. `dbs init` derives it from the directory when absent. |
| `snapshots_dir` | No | Project-specific snapshot directory. |
| `local.resolver` | No | Currently only `auto` is supported. |
| `local.url_var` | No | Name of an environment variable containing the local database URL. |
| `local.driver_var` | No | Name of an environment variable containing the Laravel driver. |
| `connections` | No | Named `op://` project connections. These override matching connections from `config.yml`. |
| `commands` | No | Map of project command names to shell commands. Names accept only lowercase letters, numbers, `-`, and `_`. |

Unknown fields remain rejected. Project connection values must be `op://`
references; direct URLs belong under `projects.<project>.connections` in the
private global file. Values such as `url_var` are names of environment
variables, never their contents. Custom commands are trusted project code:
DBSnap CLI runs them only after explicit user selection and confirmation, from
the directory containing `.dbsync.yml`. Do not store secrets inside command
strings.

## Precedence

DBSnap CLI loads the global file first, selects the global project by project ID or
registered directory, and then applies project overrides.

Local connection resolution follows:

1. `.dbsync.yml` local overrides;
2. matching global project local settings;
3. framework autodetection.

`snapshots_dir` from `.dbsync.yml` overrides global `storage.snapshots_dir`.
Connections are merged by name from `projects.<project>.connections` in the
global file and then `.dbsync.yml`. The project file overrides matching names;
there is no top-level global connection scope.
Commands are merged by name in this order: top-level global commands, the
matching `projects.<project>.commands`, then `.dbsync.yml`. Each lower level
overrides matching names from the level above. Removing an override reveals the
next definition in the chain.

## Project discovery

DBSnap CLI walks from the current directory toward the filesystem root. It recognizes:

- `.dbsync.yml`;
- `.env`;
- Laravel `artisan` and `composer.json`;
- Prisma `prisma/schema.prisma` and `prisma.config.*`;
- `package.json`.

In a monorepo, DBSnap CLI keeps the nearest framework root for `.env` and local
database discovery while still finding a parent `.dbsync.yml`.

### Laravel

Autodetection reads:

- `DB_CONNECTION` (`pgsql`, `postgres`, `postgresql`, `mysql`, or `mariadb`);
- `DB_HOST`;
- `DB_PORT`;
- `DB_DATABASE`;
- `DB_USERNAME`;
- `DB_PASSWORD`.

### Prisma

Autodetection reads `DATABASE_URL` from the selected project root `.env`.

DBSnap CLI does not execute application code during discovery or database
operations. Only commands explicitly selected from the project's `commands`
mapping are executed.
