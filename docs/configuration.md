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
| `ssh` | No | OpenSSH tunnel configuration. Omit it to connect directly. |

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

### PostgreSQL TLS policy

PostgreSQL version probes, dumps, and restores honor these URL options:
`sslmode`, `sslrootcert`, `sslcert`, `sslkey`, `sslcrl`, and `connect_timeout`.
They are passed through the client environment. URL values override the
corresponding inherited libpq environment settings. Unsupported, repeated, or
malformed options are rejected before connecting instead of being ignored.

Use `sslmode=verify-full` with trusted root certificates to verify the database
server's identity. `sslrootcert=system` also requires `verify-full`. With an SSH
tunnel, the URL hostname remains the expected certificate identity while the
TCP connection uses the local forwarded address. Use `ssh.internal_host` when
the tunnel destination differs from that hostname.

Docker receives supported policy settings by environment variable name, without
putting their values in launch arguments. Host certificate files, or
`verify-full` connections routed through a local gateway/SSH tunnel, require
native PostgreSQL tools (`clients.postgres.mode: host`). These configurations
stop with an error in Docker mode because their certificate paths or server
identity cannot be preserved by the current Docker adapter. Direct connections
to a remote hostname support `verify-full` with `sslrootcert=system` in a
compatible image.

### SSH tunnels

Use an SSH tunnel when the database is reachable only from an SSH server.
The host and port in `url` identify the database **as seen from that server**.
For example, a database listening only on the SSH server's loopback interface:

```yaml
projects:
  my-app:
    connections:
      production:
        url: "postgresql://dbuser:password@127.0.0.1:5432/app"
        ssh:
          host: bastion.example.com
          user: deploy
          port: 22
          # Optional; omit when using an SSH agent, including 1Password.
          identity_file: ~/.ssh/id_ed25519
```

For MySQL/MariaDB, use the corresponding URL and database port, usually `3306`.
The URL can also be an `op://` reference. The same `ssh` mapping is supported
in `.dbsync.yml`, where the URL must remain an `op://` reference.

| SSH field | Required | Meaning |
| --- | --- | --- |
| `host` | Yes | SSH server hostname, IP, or `Host` alias from `~/.ssh/config`. |
| `user` | No | SSH login user; inherits OpenSSH configuration/current user. Independent of the database user. |
| `port` | No | SSH server port, `1`–`65535`; inherits OpenSSH configuration or `22`. Independent of the database port. |
| `identity_file` | No | Path to an SSH identity, with `~/` expansion. Omit to use configured identities or an agent. Private key contents and SSH passwords are not accepted. |
| `internal_host` | No | Database host as seen from the SSH server. Overrides only the tunnel destination; the original URL and 1Password reference remain unchanged. The database port still comes from the URL. |
| `docker` | No | `true` treats the database host as a Docker Swarm service or container name on the SSH server. See [Docker and Dokploy databases](#docker-and-dokploy-databases). |

When a saved URL uses a public hostname but the database listens on the SSH
server's loopback interface, set `ssh.internal_host: 127.0.0.1` or pass
`--ssh-internal-host 127.0.0.1` together with `--ssh-host`. This also works with
`op://` URLs without changing the credential stored in 1Password.

Configure a connection through the private URL prompt and SSH flags:

```bash
dbs connections add production --ssh-host bastion.example.com --ssh-user deploy
dbs connections add staging --ssh-host my-ssh-alias
dbs connections edit production --ssh-host bastion.example.com --ssh-user deploy --ssh-port 2222 --ssh-key ~/.ssh/id_ed25519
dbs connections edit production --no-ssh
```

When SSH flags are supplied, they replace the previous SSH configuration;
`--ssh-host` is required. Editing without SSH flags preserves that configuration.
At the edit prompt, leave the database URL empty to keep its current value
when changing only SSH settings.
The add/edit interactive menu also offers direct connection, SSH tunnel, and
(when editing) keeping the current transport.

OpenSSH must be in `PATH`. DBSnap CLI respects `~/.ssh/config` and `SSH_AUTH_SOCK`,
including a configured 1Password SSH agent. Encrypted private keys must be
unlocked through an agent; SSH password/passphrase prompts are disabled.
The server must already be trusted in `known_hosts`. For a new server, verify
its fingerprint and establish trust with the normal `ssh` client first.

`snapshot`, `pull`, and `restore --to` open a private loopback tunnel on an
available local port before PostgreSQL preflight or database operations. They
share one SSH authentication and close their own tunnel on success, failure,
or interruption. Existing SSH sessions are left intact. `connections list`
shows the transport without resolving secrets; `connections test` validates
configuration without opening SSH or testing database connectivity.

`dbs open database --connection production` opens DBX using the same tunnel.
Keep its interactive terminal open while using DBX, then press Enter to close
the tunnel. Closing the tunnel disconnects that DBX connection. This command
requires an interactive terminal for SSH profiles because DBX's connection deep
link does not accept SSH configuration.

#### Docker and Dokploy databases

A database running in Docker without a published port, as in Dokploy, has an
internal address that can change whenever its container is recreated. Set
`docker: true` to look up the current address on every connection. Nothing is
installed on the server and no database port is exposed.

Copy the *Internal Connection URL* from the database page in Dokploy as the
profile URL, and set the SSH server that runs the database:

```yaml
projects:
  my-app:
    connections:
      production:
        url: "mysql://dbuser:password@my-app-mysql-abc123:3306/app"
        ssh:
          host: my-ssh-alias
          docker: true
```

```bash
dbs connections add production --ssh-host my-ssh-alias --ssh-docker
```

Requirements and limits:

- The SSH user must be able to run `docker` on the server. That permission is
  equivalent to root access there, so protect the SSH key accordingly.
- `ssh.host` must be the server where the database container runs. In a Docker
  Swarm with several servers, use the one running that database.
- The host in the URL, or `internal_host` when set, must be the exact Swarm
  service or container name. IP addresses and `localhost` are rejected. For a
  container using the host network, use a regular tunnel to `127.0.0.1`.
- Exactly one running container must match.
- Use the container port in the URL, usually `3306` or `5432`, not a previously
  published external port.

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
