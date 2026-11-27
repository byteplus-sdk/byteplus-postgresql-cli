# Performance Diagnostics

## Define the Target

Every database check must identify the workspace, branch, database, and role:

```bash
TARGET='--workspace-id <workspace-id> --branch-id <branch-id> \
  --database-name <database-name> --role-name <role-name>'
```

You may also use a verified-safe `--db-url`. Never write connection URLs,
passwords, or query results to logs or commit them to the repository.

`--branch-id` defaults to the workspace's default branch. `--database-name` and
`--role-name` are only inferred when the branch has exactly one of each; with
several the command fails and lists the candidates. Pass them explicitly in
diagnostics so the report names the exact target that was measured.

## Run Built-In CLI Checks First

```bash
byteplus-postgresql-cli inspect db db-stats $TARGET --output json
byteplus-postgresql-cli inspect db table-stats $TARGET --output json
byteplus-postgresql-cli inspect db index-stats $TARGET --output json
byteplus-postgresql-cli db advisors $TARGET --output json
```

Focus on:

- `db-stats`: Database size and cache hit rate.
- `table-stats`: Table size, estimated row count, and dead tuples.
- `index-stats`: Index size and scan count.
- `db advisors`: Dead tuples, missing primary keys, unused indexes, long
  transactions, and slow queries.

`db advisors` returns one finding per check with a severity and remediation hint.
A check that cannot run — typically a slow-query check when
`pg_stat_statements` is not installed — is reported as `skipped`. Do not
interpret `skipped` as "no slow queries"; it means the evidence is missing.

## Queries and Connections

```bash
byteplus-postgresql-cli inspect db long-running-queries $TARGET --output json
byteplus-postgresql-cli inspect db locks $TARGET --output json
byteplus-postgresql-cli inspect db blocking $TARGET --output json
byteplus-postgresql-cli inspect db outliers $TARGET --output json
byteplus-postgresql-cli inspect db calls $TARGET --output json
byteplus-postgresql-cli inspect db role-stats $TARGET --output json
```

`long-running-queries` uses a fixed five-minute threshold, so a query that has
been blocking others for two minutes does not appear there. Use `blocking` and
`locks` for short-lived contention.

When blocking is found, record the blocked PID, blocking PID, database, and
query text before assessing business impact. The CLI does not expose a
terminate-backend command; do not run `pg_terminate_backend` through `db query`
without explicit confirmation and a named target.

`outliers` and `calls` read `pg_stat_statements`. If that extension is absent,
both fail rather than returning an empty result — treat the failure as "no
visibility", not "no slow queries".

## Tables, Indexes, and Vacuum

```bash
byteplus-postgresql-cli inspect db vacuum-stats $TARGET --output json
byteplus-postgresql-cli inspect db bloat $TARGET --output json
byteplus-postgresql-cli inspect db traffic-profile $TARGET --output json
byteplus-postgresql-cli inspect db replication-slots $TARGET --output json
```

Recommended order:

1. Confirm that statistics are fresh (`vacuum-stats` shows `last_analyze` and
   `last_autoanalyze`).
2. Find tables with a high dead-tuple ratio and active writes (`bloat`,
   `traffic-profile`).
3. Check whether related indexes are being used (`index-stats`).
4. Use long transactions and locks to determine why Vacuum may not reclaim
   space.
5. Run the same checks again after any change.

An idle replication slot with a stale `restart_lsn` prevents WAL cleanup and can
grow storage without any table growing. Check `replication-slots` when storage
usage rises but `table-stats` does not explain it.

Do not drop an index based only on `idx_scan = 0`; a low-frequency index may
support a critical query or a uniqueness constraint.

## Slow Query Analysis

Use `EXPLAIN` for a specific query. By default, do not run `EXPLAIN ANALYZE`
directly in production because it executes the statement:

```bash
byteplus-postgresql-cli db query $TARGET \
  'EXPLAIN (COSTS, BUFFERS, VERBOSE, FORMAT JSON)
   SELECT ...'
```

Use `EXPLAIN ANALYZE` only after the user confirms that execution is allowed and
the SQL is idempotent or read-only:

```bash
byteplus-postgresql-cli db query $TARGET \
  'EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
   SELECT ...'
```

When reading the plan, check:

- Whether actual and estimated row counts differ substantially.
- Whether a large table is being scanned unnecessarily.
- Whether a join produces a large intermediate result.
- Whether Sort or Hash operations spill to disk (`Sort Method: external merge`).
- Whether filters, joins, or ordering expressions lack useful indexes.

`BUFFERS` separates logical reads from physical reads. High `shared read` with
low `shared hit` on a hot table points at cache pressure; high `shared hit` alone
points at the query touching too many pages.

## Connect Latency Versus Query Latency

If a command feels slow, separate the three segments before blaming the database:

1. Control-plane resolution (`workspaces get`, `branches get`) — an API call.
2. Connection establishment — endpoint, TLS, and authentication.
3. Query execution — what `EXPLAIN` and `pg_stat_statements` describe.

Run `status --output json` first when the failure is authentication-shaped, and
`inspect db db-stats` when it is query-shaped. A slow first call followed by fast
repeats is usually connection setup, not the query.

## Capability Boundary

The CLI provides query and diagnostic operations; it does not automatically tune
parameters, drop indexes, run Vacuum, terminate sessions, or resize databases.
Explain the target, impact, and rollback plan before any write operation.

For indexing changes see `indexing.md`; for plan interpretation and SQL rewrites
see `query-optimization.md`; for lock and transaction behaviour see
`transaction-isolation.md`.
