# Data Plane

The control plane resolves workspace, branch, database, role, compute, and
endpoint metadata. PostgreSQL data-plane commands then connect to the database
using the resolved connection information.

## Commands

```bash
byteplus-postgresql-cli connection-string \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --database-name <database-name> \
  --role-name <role-name>

byteplus-postgresql-cli db query 'select now()' \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --database-name <database-name> \
  --role-name <role-name>
```

`psql`, `db dump`, and `db pull` require the corresponding local PostgreSQL
client binary. Passwords are masked by default; only use an explicit reveal
option when the output destination is controlled and safe.

Data-plane access does not change the control-plane lifecycle. Stopping or
deleting a workspace invalidates its database connectivity.
