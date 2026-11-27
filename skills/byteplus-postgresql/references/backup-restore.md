# Backup and Restore

`db dump` and `db pull` use local PostgreSQL client tools and the selected
database connection. Preview commands with `--dry-run` where supported before
writing files.

```bash
byteplus-postgresql-cli db dump --dry-run \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --database-name <database-name> \
  --role-name <role-name>
```

Verify the output path before executing a dump. Do not put passwords in shell
history or commit generated SQL dumps. Branch restore is a control-plane
operation and should be treated separately from logical backup restoration.
