# Query Optimization

## Workflow

When optimizing a query on BytePlus PostgreSQL, follow this order:

1. Identify the region, workspace, branch, database, and role.
2. Obtain the original SQL, parameter distribution, and expected result set.
3. Run `EXPLAIN` without `ANALYZE` first.
4. Run `EXPLAIN ANALYZE` for read-only SQL only after user confirmation.
5. Check statistics, indexes, and locks.
6. Revalidate the plan and results after changing SQL or schema.

```bash
TARGET='--workspace-id <workspace-id> --branch-id <branch-id> \
  --database-name <database-name> --role-name <role-name>'

byteplus-postgresql-cli db query $TARGET \
  'EXPLAIN (COSTS, BUFFERS, FORMAT JSON) SELECT ...'
```

Add `--output json` when the plan will be parsed by a tool rather than read by a
person. The plan itself is returned as rows, so the global output format applies
to the envelope, not to the plan text.

## Read Execution Plans

Focus on:

- The difference between actual and planned row counts, which may indicate stale
  statistics or inaccurate selectivity estimates.
- `Seq Scan`: Confirm whether scanning the large table is actually necessary.
  A sequential scan is correct for a table that fits in a few pages or when the
  predicate matches most rows.
- `Index Scan` and `Bitmap Heap Scan`: Confirm that the index predicate is
  effective and that the bitmap does not degenerate into a heap-wide read.
- `Nested Loop`: Confirm that the outer relation does not cause excessive
  repeated lookups. `rows=` on the inner side multiplied by the loop count is
  the real cost driver.
- `Sort` and `HashAggregate`: Check whether memory and input size are
  appropriate, and whether the sort spilled (`external merge Disk`).
- `Planning Time` versus `Execution Time`: Distinguish planning latency from
  execution latency. High planning time on a simple query suggests too many
  joins, partitions, or prepared-statement pressure.

Do not draw conclusions from a single execution time. Compare representative
parameters, multiple samples, and peak-traffic data.

## Common Fixes

### Missing Filter Index

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_status_created_at
ON public.orders (status, created_at);
```

Creating an index is a write operation that consumes resources. Check existing
indexes, table size, write traffic, and whether online creation is allowed before
execution. See `indexing.md` for index-shape choices.

### Cardinality Misestimates

Check statistics and column distribution before considering statistics targets or
`ANALYZE`:

```sql
SELECT attname, n_distinct, most_common_vals
FROM pg_stats
WHERE schemaname = 'public' AND tablename = 'orders';
```

Run `ANALYZE public.orders` to refresh statistics. Do not change global planner
parameters directly; parameter visibility and modification rights depend on the
managed service configuration.

Correlated columns are a common cause: the planner multiplies independent
selectivity estimates and underestimates the result. Extended statistics can fix
this when the platform allows creating them:

```sql
CREATE STATISTICS orders_status_customer_stats (dependencies)
ON status, customer_id FROM public.orders;
ANALYZE public.orders;
```

### OFFSET Pagination

Large offsets make the database scan and discard preceding rows. Prefer keyset
pagination with stable ordering keys:

```sql
SELECT id, created_at, payload
FROM public.events
WHERE (created_at, id) < ($1, $2)
ORDER BY created_at DESC, id DESC
LIMIT 100;
```

The ordering key must be unique or the page boundary becomes ambiguous. Include
the tiebreaker column in the index for the ordering to stay index-supported.

### Implicit Type Coercion

Keep filter values aligned with the column type and avoid wrapping indexed
columns in unnecessary functions:

```sql
-- Prefer a typed parameter or literal matching user_id's type.
WHERE user_id = $1
```

Two frequent cases:

- Comparing a `bigint` column against a text literal in a way that forces a cast
  on the column side.
- Filtering a `timestamptz` column with a string that resolves to a different
  zone than intended.

When a function is genuinely required, index the expression instead of the
column:

```sql
CREATE INDEX CONCURRENTLY idx_users_lower_email
ON public.users (lower(email));
```

### Over-Fetching Columns

`SELECT *` on a wide table forces heap access for every column even when only an
indexed subset is needed. Listing columns enables index-only scans when the
visibility map is current.

## EXPLAIN ANALYZE Safety

`EXPLAIN ANALYZE` executes the statement. Do not run it on `INSERT`, `UPDATE`,
`DELETE`, or functions with side effects unless the user explicitly confirms it
and a transaction rollback plan exists. Even read-only queries can cause large
scans and lock waits.

There is no dry-run mode for `EXPLAIN ANALYZE`. If a rollback plan is needed,
wrap the statement explicitly and roll back:

```sql
BEGIN;
EXPLAIN (ANALYZE, BUFFERS) UPDATE ...;
ROLLBACK;
```

Do this only when the write is cheap enough that executing it twice is safe, and
never on a branch whose changes will be promoted.

## Verification

After optimization, verify:

- The query result is still correct, including row counts at page boundaries.
- The plan improves across representative parameters rather than only one case.
- Write cost and lock contention have not increased.
- `inspect db index-stats`, `table-stats`, and `db advisors` show no new material
  problems.

The CLI does not automatically rewrite SQL, change planner parameters, or create
indexes; it executes the query and returns results after the target is explicitly
identified.
