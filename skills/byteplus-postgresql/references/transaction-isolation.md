# Transaction Isolation and Concurrency

This reference covers concurrency safety when executing SQL through the BytePlus
CLI. The CLI does not automatically retry transactions, resolve deadlocks, or
choose an isolation level.

## Inspect Transaction State

```bash
TARGET='--workspace-id <workspace-id> --branch-id <branch-id> \
  --database-name <database-name> --role-name <role-name>'

byteplus-postgresql-cli db query $TARGET 'SHOW transaction_isolation'
byteplus-postgresql-cli inspect db long-running-queries $TARGET --output json
byteplus-postgresql-cli inspect db locks $TARGET --output json
byteplus-postgresql-cli inspect db blocking $TARGET --output json
```

PostgreSQL normally defaults to `READ COMMITTED`. Do not assume that multiple
queries in one transaction see exactly the same snapshot.

`db query` runs each invocation as its own implicit transaction unless the SQL
itself opens one. A multi-statement `BEGIN ... COMMIT` file runs on a single
connection, but nothing retries it if a statement fails midway — the failure is
returned and the transaction is left for the server to abort.

## Lost Updates

Avoid read-then-write patterns that overwrite concurrent updates:

```sql
-- Prefer an atomic update.
UPDATE accounts
SET balance = balance - 100
WHERE id = 42;
```

If an update must depend on a read result, use a row lock in the same transaction
and check the affected row count:

```sql
BEGIN;
SELECT balance FROM accounts WHERE id = 42 FOR UPDATE;
UPDATE accounts SET balance = balance - 100 WHERE id = 42;
COMMIT;
```

`FOR UPDATE` blocks concurrent writers of that row until commit. Use
`FOR NO KEY UPDATE` when the row is not being used as a reference target, and
`SKIP LOCKED` for queue-style consumers that should not wait behind a locked row.

Before executing multi-statement SQL through the CLI, confirm the target,
transaction boundaries, and failure handling:

```bash
byteplus-postgresql-cli db query $TARGET --file ./transaction.sql
```

`db query` reports the error and row counts; it does not print whether the
transaction committed. Include an explicit `COMMIT` in the file or the changes
will be rolled back when the connection closes.

## Isolation Levels

- `READ COMMITTED`: Best default compatibility and throughput, but each statement
  may see a new snapshot. Two identical `SELECT`s in one transaction can return
  different rows.
- `REPEATABLE READ`: Provides a stable transaction snapshot, but concurrent
  updates may return a serialization error (`could not serialize access due to
  concurrent update`).
- `SERIALIZABLE`: Prevents more concurrency anomalies, including write skew, but
  requires application-level retries.

For critical money, inventory, or state transitions, define the business
invariants before choosing an isolation level. Do not treat `SERIALIZABLE` as a
switch that removes the need for retries.

```sql
BEGIN ISOLATION LEVEL SERIALIZABLE;
-- read, validate, write
COMMIT;
```

Note that `REPEATABLE READ` in PostgreSQL also prevents phantom reads, which is
stronger than the SQL standard requires for that level. The remaining gap it does
not close is write skew, which needs `SERIALIZABLE`.

## Retries and Deadlocks

The application or caller must distinguish:

- Serialization failure (`40001`): Retry only after confirming that the
  transaction is idempotent.
- Deadlock detected (`40P01`): Usually roll back, adjust lock ordering, or retry.
  PostgreSQL picks one victim, so the caller cannot assume which statement failed.
- Lock timeout (`55P03`): Investigate the blocker before changing the timeout.
- Statement timeout (`57014`): Optimize or split the SQL instead of only
  increasing the timeout.

Retries need a limit, exponential backoff, and an idempotency guarantee. Do not
blindly repeat a transaction with external side effects.

The CLI does not retry for you. If a `db query --file` run fails with `40001` or
`40P01`, the caller must decide whether to re-run it, and must first confirm that
the failed attempt left no partial effect.

## Long Transactions and Locks

Before executing a write, check:

```bash
byteplus-postgresql-cli inspect db long-running-queries $TARGET --output json
byteplus-postgresql-cli inspect db blocking $TARGET --output json
```

Long transactions block Vacuum, hold locks, and increase rollback cost.
Applications should commit or roll back quickly and avoid putting user
interaction, network requests, or large external calls inside a database
transaction.

An idle-in-transaction session is worse than a slow one: it holds locks and pins
the oldest snapshot indefinitely. Check for it directly:

```sql
SELECT pid, state, now() - state_change AS idle_for, query
FROM pg_stat_activity
WHERE state LIKE 'idle in transaction%'
ORDER BY state_change;
```

## DDL and Locking

DDL takes locks that can queue behind a long transaction, and once queued it
blocks every later query on the same table. That queueing is what turns a
millisecond `ALTER TABLE` into an outage.

Before DDL on a busy table:

1. Confirm no long transaction is holding a conflicting lock.
2. Prefer metadata-only changes (adding a nullable column, adding a constant
   default).
3. Set a short `lock_timeout` so the DDL fails fast instead of queueing:

```sql
SET lock_timeout = '3s';
ALTER TABLE public.orders ADD COLUMN note text;
```

The CLI does not set `lock_timeout` for you. A DDL statement issued through
`db query` uses the session default, which is normally unlimited.

## Verification

After a concurrent change, verify at least:

- The affected row count and business invariants.
- Whether blocking, deadlocks, or long transactions occurred.
- `inspect db vacuum-stats` and `db advisors`.
- Retry counts and the final result.

Record the transaction SQL, target branch, and verification result, but never
record passwords or complete connection URLs.

See `performance-diagnostics.md` for the surrounding diagnostic workflow and
`schema-design.md` for migration sequencing.
