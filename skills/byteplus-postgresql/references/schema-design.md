# Schema Design

## Pre-Design Checks

First confirm the target branch, existing databases, and roles:

```bash
TARGET='--workspace-id <workspace-id> --branch-id <branch-id> \
  --database-name <database-name> --role-name <role-name>'

byteplus-postgresql-cli databases list --workspace-id <workspace-id> \
  --branch-id <branch-id> --output json
byteplus-postgresql-cli roles list --workspace-id <workspace-id> \
  --branch-id <branch-id> --output json
byteplus-postgresql-cli db pull $TARGET --file ./schema-before.sql
```

Schema design and changes must be tied to an explicit branch. Do not execute DDL
before confirming the target. A BytePlus workspace can carry several branches,
and a change applied to the default branch is immediately visible to every client
pointed at it.

## Core Design Principles

- Use lowercase `snake_case` identifiers and avoid quoted mixed-case names.
  Quoted identifiers must be quoted at every use site, which breaks naive tooling.
- Use identity columns or an explicit sequence for primary keys.
- Prefer `timestamptz` for points in time. `timestamp` silently drops the zone and
  is the most common cause of cross-region reporting errors.
- Use suitable numeric types, integers, and constraints for amounts, counts, and
  boundaries. `numeric` for money, `bigint` for counters that can grow, `int` only
  when the ceiling is genuinely bounded.
- For frequently changing enumerated states, prefer a lookup table or `CHECK`.
- Foreign-key columns usually need their own indexes; PostgreSQL does not create
  them automatically, and an unindexed FK turns every parent delete into a full
  scan of the child table.
- Define `ON DELETE` behavior explicitly; do not default to `CASCADE`.
- Define clear uniqueness and lifecycle constraints for tenants, business
  entities, and audit fields.

Example:

```sql
CREATE TABLE public.orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id bigint NOT NULL,
    customer_id bigint NOT NULL,
    status text NOT NULL CHECK (status IN ('pending', 'paid', 'cancelled')),
    total numeric(14, 2) NOT NULL CHECK (total >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT orders_tenant_id_key UNIQUE (tenant_id, id)
);

CREATE INDEX orders_tenant_customer_idx
ON public.orders (tenant_id, customer_id);
```

Adjust the constraints and indexes to the actual model; do not copy this example
directly into a production database. Note that `UNIQUE (tenant_id, id)` is what
makes `id` usable as a tenant-scoped reference target; a bare `id` primary key
alone does not enforce that a child row points at a parent in the same tenant.

## Safe Changes

Prefer a sequence of compatibility-preserving steps:

1. Add a nullable column or a column with a safe default.
2. Deploy application code that supports both old and new fields.
3. Backfill data and validate it in batches.
4. Add `NOT NULL`, uniqueness, or foreign-key constraints afterward.
5. Remove the old field last.

Two PostgreSQL specifics that change the cost of this sequence:

- Adding a column with a constant default is metadata-only since PostgreSQL 11,
  but a volatile default (`now()`, `gen_random_uuid()`) rewrites the table.
- Adding `NOT NULL` without a default scans the table. `ADD CONSTRAINT ... NOT
  VALID` plus a later `VALIDATE CONSTRAINT` lets you split the lock from the scan
  for foreign keys and checks.

Use `db query --file` for reviewed SQL, or use schema diff to inspect branch
differences:

```bash
byteplus-postgresql-cli db query $TARGET --file ./migration.sql
byteplus-postgresql-cli branches diff \
  --source-branch-id <source-branch-id> \
  --source-database-name <source-database> \
  --source-schema-name public \
  --target-branch-id <target-branch-id> \
  --target-database-name <target-database> \
  --target-schema-name public
```

`branches diff` returns a job. Follow it with `schema-diff status`, `schema-diff
result`, and `schema-diff download` to inspect the status and migration SQL:

```bash
byteplus-postgresql-cli schema-diff status --workspace-id <workspace-id> --job-id <job-id>
byteplus-postgresql-cli schema-diff result --workspace-id <workspace-id> --job-id <job-id>
byteplus-postgresql-cli schema-diff download --workspace-id <workspace-id> --job-id <job-id>
```

Generated SQL is not automatically approved. Read it before applying it, and
check for statements that rewrite large tables or drop objects.

## Branch-Based Migration Flow

BytePlus branches make the review step cheap:

1. Create a branch from the current production branch.
2. Apply and validate the DDL on the branch.
3. Diff the branch against its parent to confirm the exact change set.
4. Apply the reviewed SQL to the target branch.

The diff shows schema differences only. It does not carry data backfills, so a
migration that depends on backfilled data still needs an explicit plan.

## Partitioning and JSONB

Partition only when data volume, lifecycle, or query patterns justify it. Measure
the unpartitioned table first, then choose range, list, or hash partitioning; the
partition key must match common filters. A partitioned table with a partition key
absent from the query reads every partition.

JSONB is suitable for attributes with high structural variability and weak
relational requirements. Do not put core filters, uniqueness rules, and
cross-table relationships entirely in JSONB; extract frequently queried paths
into ordinary columns and index them when needed.

```sql
-- Queryable attribute promoted to a column, with the raw payload retained.
ALTER TABLE public.events ADD COLUMN tenant_id bigint;
UPDATE public.events SET tenant_id = (payload ->> 'tenant_id')::bigint
WHERE tenant_id IS NULL;
```

Backfill in batches on a large table; a single `UPDATE` takes a long transaction,
holds locks, and generates a full-table WAL stream.

## Post-Change Verification

```bash
byteplus-postgresql-cli db pull $TARGET --file ./schema-after.sql
byteplus-postgresql-cli inspect db table-stats $TARGET --output json
byteplus-postgresql-cli inspect db index-stats $TARGET --output json
byteplus-postgresql-cli db advisors $TARGET --output json
```

Compare `schema-before.sql` with `schema-after.sql` to confirm the applied change
matches the reviewed one. `db advisors` flags missing primary keys and unused
indexes, both of which are easy to introduce during a rushed migration.

For DDL on a production branch, record the SQL, target, result, duration, and
rollback plan. Never put connection passwords in migration files or audit
artifacts.

See `transaction-isolation.md` for lock behaviour during DDL and
`indexing.md` for the index decisions inside a migration.
