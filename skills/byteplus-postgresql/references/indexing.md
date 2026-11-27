# Indexing

## Inventory Indexes Through the CLI

```bash
TARGET='--workspace-id <workspace-id> --branch-id <branch-id> \
  --database-name <database-name> --role-name <role-name>'

byteplus-postgresql-cli inspect db index-stats $TARGET --output json
byteplus-postgresql-cli inspect db table-stats $TARGET --output json
byteplus-postgresql-cli db query $TARGET \
  'SELECT schemaname, tablename, indexname, indexdef
   FROM pg_indexes
   ORDER BY schemaname, tablename, indexname'
```

Before changing indexes, confirm:

- The actual size of the tables and indexes.
- Access patterns for filters, joins, ordering, and uniqueness constraints.
- Whether `idx_scan` represents real production traffic; statistics reset on
  restart and a freshly promoted branch carries no workload history.
- Whether an equivalent or left-prefix duplicate index already exists.
- Whether the new index will increase write, storage, and maintenance costs.

`index-stats` reports `idx_scan` only. It does not report index-only scan counts
separately, so confirm with `pg_stat_user_indexes` when that distinction matters.

## Index Types

- B-tree: The default choice for equality, range, ordering, and most ordinary
  queries.
- GIN: Suitable for containment operations on JSONB, arrays, and full-text
  search.
- GiST: Suitable for ranges, geometric data, and selected extension types.
- BRIN: Suitable for very large tables whose data follows physical order, such
  as append-only time-series tables.
- Hash: Limited to specific equality workloads and should not be the default
  choice.

Choose the index type from the actual operator class and query predicates rather
than mechanically from the column type. A B-tree on a `jsonb` column rarely
serves the containment queries people actually write; that needs GIN with the
right operator class.

## Composite Indexes

Column order in a composite index should match the most common filtering and
ordering path:

```sql
CREATE INDEX CONCURRENTLY idx_events_tenant_created
ON public.events (tenant_id, created_at DESC);
```

Place highly selective columns that are frequently used for equality filtering
before range or ordering columns when that matches the workload. A composite
index on `(tenant_id, created_at)` also serves queries filtering only on
`tenant_id`, but not queries filtering only on `created_at`.

Always verify with real query plans; a composite index cannot replace every
single-column index.

## Partial and Covering Indexes

Consider a partial index for a stable, frequently queried subset:

```sql
CREATE INDEX CONCURRENTLY idx_jobs_pending_created
ON public.jobs (created_at)
WHERE status = 'pending';
```

The predicate must appear in the query for the planner to use the index. A
partial index is small and cheap to maintain only while the qualifying subset
stays small; a predicate that matches most rows gives no benefit.

`INCLUDE` can cover a small number of returned columns and reduce heap visits,
but it increases index size:

```sql
CREATE INDEX CONCURRENTLY idx_users_email
ON public.users (email) INCLUDE (display_name);
```

Do not add large fields or rarely returned columns to `INCLUDE` without
measuring the tradeoff. `INCLUDE` columns do not participate in the search key.

## Create and Drop

The CLI has no dedicated index-management command, so use `db query` or `psql`
to execute SQL. This is a write operation; confirm the target and impact first:

```bash
byteplus-postgresql-cli db query $TARGET \
  'CREATE INDEX CONCURRENTLY idx_name ON public.table_name (column_name)'
```

For reviewed multi-statement SQL, keep it in a file and pass `--file` instead of
inlining it in shell history:

```bash
byteplus-postgresql-cli db query $TARGET --file ./index-changes.sql
```

`CREATE INDEX CONCURRENTLY` is usually suitable for online workloads, but:

- It takes longer than a plain `CREATE INDEX`.
- It cannot run inside a transaction block, so it cannot be combined with other
  DDL in one transactional file.
- On failure it leaves an `INVALID` index behind that still consumes writes
  until it is dropped.

Check the result afterward:

```bash
byteplus-postgresql-cli db query $TARGET \
  "SELECT schemaname, indexname, indexdef
   FROM pg_indexes
   WHERE indexname = 'idx_name'"
```

An invalid index is visible in `pg_index` with `indisvalid = false`:

```sql
SELECT c.relname AS index_name, i.indisvalid
FROM pg_index i
JOIN pg_class c ON c.oid = i.indexrelid
WHERE NOT i.indisvalid;
```

Drop and recreate rather than trying to repair it.

Before dropping an index, confirm that it is not backing a primary key, unique
constraint, or foreign key, and is not a critical low-frequency access path. Do
not drop an index based only on `idx_scan = 0`:

- The index may enforce uniqueness or support a constraint.
- The workload window may be too short to have exercised it.
- The query that needs it may run monthly.

## Verify Index Effectiveness

```bash
byteplus-postgresql-cli db query $TARGET \
  'EXPLAIN (COSTS, BUFFERS, FORMAT JSON)
   SELECT ... WHERE column_name = ...'
byteplus-postgresql-cli inspect db index-stats $TARGET --output json
```

After optimization, observe the query plan, write latency, index size, Vacuum
pressure, and lock waits together. An index improves an access path but cannot
fix incorrect query logic or severely stale statistics.

Watch for these signals after adding an index:

- Write-heavy tables show higher `n_tup_upd` cost and more WAL volume.
- The index never appears in `EXPLAIN` output for the intended query, which
  usually means the predicate or type does not match the index definition.
- `pg_stat_user_indexes.idx_scan` stays at zero across a full business cycle.

See `performance-diagnostics.md` for the surrounding diagnostic workflow and
`query-optimization.md` for reading the plan itself.
