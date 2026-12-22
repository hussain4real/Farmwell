---
title: Binary database dumps with PostgreSQL
weight: 3
---

PostgreSQL has the ability to produce binary database dumps via the `pg_dump` command, which can produce smaller files than the SQL format and be faster to restore. See the [full list](https://www.postgresql.org/docs/current/app-pgdump.html) of `pg_dump` flags.

To take advantage of this, set the extra flags for `pg_dump` in the package's configuration callback. Import `dbdumper "github.com/spatie/db-dumper-go"`:

```go
cfg.Dump.Configure = func(name string, dumper *dbdumper.Dumper) error {
    if dumper.Database == dbdumper.PostgreSQL {
        dumper.ExtraOptions = append(dumper.ExtraOptions, "--format=c")
    }
    return nil
}
```

You can also change the file extension of the database dump file to signify that it is not a text SQL file:

```go
cfg.Dump.Extension = "backup"
```

Restore a custom-format dump with `pg_restore`, not `psql`.
