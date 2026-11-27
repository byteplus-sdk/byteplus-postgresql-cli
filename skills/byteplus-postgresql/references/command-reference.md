# Command Reference

## Authentication and configuration

- `status`: show resolved, masked authentication metadata.
- `login` / `logout`: manage browser Console Login profiles.
- `configure set|get|list`: manage static BytePlus profiles.
- `configure profile <name>`: switch the profile `current` points at.
- `configure region <region>`: update the region stored in a profile.
- `configure delete <name>`: remove a profile; needs `--yes` or typed confirmation.
- `config status`: show local CLI configuration state.

## Resources

- `workspaces`: list, inspect, create, start, stop, rename, and configure
  PostgreSQL workspaces.
- `branches`: list, inspect, create, update, restart, restore, and set the
  default branch.
- `computes`: list, inspect, create, update, restart, delete, and configure
  compute nodes.
- `databases`: list, create, and delete databases.
- `roles`: list, create, delete, and reset PostgreSQL role passwords.
- `endpoints`: list connection endpoints.
- `projects`: summarize visible workspace projects.
- `operations`: inspect asynchronous operations.

Use `--output json` for automation and pass `--workspace-id` and
`--branch-id` explicitly whenever a command supports those flags.

## Data plane

- `connection-string`: resolve a masked connection string.
- `psql`: start the local PostgreSQL client.
- `db query`: execute SQL when explicitly requested.
- `db dump` / `db pull`: use local `pg_dump` for backup or schema retrieval.
- `inspect db <check>` / `db advisors`: run database diagnostics.
- `schema-diff`: create and inspect branch schema diff jobs.

`inspect db` checks: `db-stats`, `table-stats`, `index-stats`, `role-stats`,
`long-running-queries`, `locks`, `blocking`, `replication-slots`,
`vacuum-stats`, `traffic-profile`, `outliers`, `calls`, `bloat`.

## Database knowledge references

- `schema-design.md`: table design, migrations, partitioning, JSONB boundaries.
- `indexing.md`: index types, composite/partial/covering, online creation.
- `query-optimization.md`: plan reading, keyset pagination, statistics fixes.
- `performance-diagnostics.md`: diagnostic order, bloat, vacuum, blocking.
- `transaction-isolation.md`: isolation levels, retries, DDL locking.

## Safety

Do not use `--reveal`, destructive commands, or write SQL in automation unless
the target and impact have been explicitly verified.
