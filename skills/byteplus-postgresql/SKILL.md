---
name: byteplus-postgresql
description: "BytePlus PostgreSQL. 管理 BytePlus AIDAP PostgreSQL 项目、工作区、分支、计算资源、数据库、角色、端点和异步操作；支持执行 psql、SQL、数据库导出与 Schema 检查，并提供 PostgreSQL 监控元数据查询和只读 MCP 集成。"
version: 0.1.0
license: MIT
metadata:
  openclaw:
    emoji: "🐘"
    requires:
      bins:
        - byteplus-postgresql-cli
    os:
      - darwin
      - linux
      - windows
---

# BytePlus PostgreSQL

Use `byteplus-postgresql-cli` for BytePlus PostgreSQL control-plane and data-plane workflows. This CLI is dedicated to BytePlus and uses a fixed command tree.

## Installation

Install the CLI from the public npm package `@byteplus-postgresql/cli`. If
`byteplus-postgresql-cli` is not available, install the latest release before
running any workflow:

```bash
npx @byteplus-postgresql/cli@latest install
byteplus-postgresql-cli version
```

Do not assume the repository source or a locally built binary is available.
The npm installer also installs the bundled `byteplus-postgresql` Skill for
supported agents.

## Configuration

- Region: `ap-southeast-1`
- Credentials: `~/.byteplus` and `BYTEPLUS_*`
- Never expose passwords, STS tokens, or connection URLs in logs or generated artifacts.

Prefer explicit regions for automation:

```bash
byteplus-postgresql-cli --region ap-southeast-1 status
```

## Read-Only Inspection

Check `status` first, pass workspace and branch IDs explicitly, and prefer JSON output. Do not run create, delete, start, stop, rename, configure, or database write commands unless explicitly requested.

```bash
byteplus-postgresql-cli --region ap-southeast-1 workspaces get <workspace-id> --output json
byteplus-postgresql-cli --region ap-southeast-1 branches get <branch-id> --workspace-id <workspace-id> --output json
byteplus-postgresql-cli --region ap-southeast-1 computes list --workspace-id <workspace-id> --branch-id <branch-id> --output json
byteplus-postgresql-cli --region ap-southeast-1 databases list --workspace-id <workspace-id> --branch-id <branch-id> --output json
byteplus-postgresql-cli --region ap-southeast-1 roles list --workspace-id <workspace-id> --branch-id <branch-id> --output json
```

Respect `total`, `limit`, and `offset` in paginated responses.

## MCP

Use the same BytePlus context for MCP:

```bash
byteplus-postgresql-cli --region ap-southeast-1 mcp serve \
  --workspace-id <workspace-id> \
  --read-only
```

All bundled MCP tools are currently marked read-only, so `--read-only` does not
currently reduce the default tool set. It protects against future mutating
tools. It is not a replacement for BytePlus IAM or database permissions;
`query_read_only` additionally enforces a SQL allowlist and a read-only
database transaction.

MCP follows the fixed BytePlus command surface.

## Database Access

Use `connection-string` or `psql` only when data-plane access is explicitly requested. Never expose passwords, STS tokens, or connection URLs in logs or generated artifacts.

## Database Knowledge

Load the matching reference before giving schema, index, query, or concurrency advice:

- `references/schema-design.md`: table design, type choices, safe migration steps, partition and JSONB boundaries.
- `references/indexing.md`: index type selection, composite/partial/covering indexes, online creation and invalid-index recovery.
- `references/query-optimization.md`: reading plans, cardinality misestimates, keyset pagination, `EXPLAIN ANALYZE` safety.
- `references/performance-diagnostics.md`: built-in `inspect db` checks, bloat and vacuum, blocking, slow-query triage.
- `references/transaction-isolation.md`: isolation levels, lost updates, retry classes, DDL locking and `lock_timeout`.

See `references/provider-capabilities.md` for BytePlus capability details.
