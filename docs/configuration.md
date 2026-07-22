# Configuration

DBS reads its global configuration from `$XDG_CONFIG_HOME/dbs/config.yml` when
`XDG_CONFIG_HOME` is set, otherwise from `~/.config/dbs/config.yml`. The CLI
writes this file with mode `0600`.

```yaml
storage:
  snapshots_dir: ~/DatabaseBackups

connections:
  production:
    url: op://Private/App Production/database_url

projects:
  app:
    directory: ~/Projects/app
    default_source: production
    local:
      resolver: auto
```

The project file is `.dbsync.yml`:

```yaml
project: app
local:
  resolver: auto
```

Project configuration overrides the matching global project. It may name an
environment variable through `url_var` or `driver_var`, but it cannot contain
connection URLs, passwords, tokens, or `op://` references. Unknown fields are
rejected.

Laravel discovery reads the standard `DB_*` variables. Prisma discovery reads
`DATABASE_URL`. DBS parses `.env`; it never executes PHP or JavaScript to obtain
configuration.
