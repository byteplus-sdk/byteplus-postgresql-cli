# BytePlus PostgreSQL CLI

`byteplus-postgresql-cli` manages BytePlus AIDAP PostgreSQL workspaces, branches,computes, databases, roles, endpoints, and database access.

Source code and issue tracking: https://github.com/byteplus-sdk/byteplus-postgresql-cli

## Install

Install the CLI from the public npm registry at
[npmjs.com](https://www.npmjs.com/package/@byteplus-postgresql/cli):

```bash
npx @byteplus-postgresql/cli@latest install
byteplus-postgresql-cli --help
```

## Authentication

Check the current authentication and region configuration:

```bash
byteplus-postgresql-cli status --output json
```

For interactive login, run:

```bash
byteplus-postgresql-cli login
```

When `--region` is omitted, the login command opens an interactive region selector. Use the up/down arrow keys to choose a region and press Enter to confirm. The selected region is saved to the profile and used for subsequent API calls.

To select a region non-interactively, pass it explicitly:

```bash
byteplus-postgresql-cli login --region ap-southeast-1
```

For headless login, use remote mode and specify the region when needed:

```bash
byteplus-postgresql-cli login --remote --region ap-southeast-1
```

To authenticate without saving a profile region:

```bash
byteplus-postgresql-cli login --skip-region
```

The installer also registers the bundled `byteplus-postgresql` Skill for
compatible agent clients. It uses
`$TRAE_HOME/skills/byteplus-postgresql` when `TRAE_HOME` is set; otherwise it
uses `~/.agents/skills/byteplus-postgresql`.

For automation, use environment credentials:

```bash
export BYTEPLUS_ACCESS_KEY='<access-key-id>'
export BYTEPLUS_SECRET_KEY='<secret-access-key>'
export BYTEPLUS_SESSION_TOKEN='<session-token>' # optional
export BYTEPLUS_REGION='ap-southeast-1'          # optional
```

To save a static profile:

```bash
byteplus-postgresql-cli configure set \
  --profile default \
  --access-key '<access-key-id>' \
  --secret-key '<secret-access-key>'
```

Do not commit or print access keys, secret keys, STS tokens, database passwords, or complete connection URLs.

## Common commands

```bash
byteplus-postgresql-cli --region ap-southeast-1 workspaces list --output json
byteplus-postgresql-cli workspaces get <workspace-id> --output json
byteplus-postgresql-cli branches list --workspace-id <workspace-id> --output json
byteplus-postgresql-cli computes list \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --output json
byteplus-postgresql-cli databases list \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --output json
```

Read the target resource before write operations. Confirm the target and
impact before deletion, stop/restart, network changes, password changes, or
non-read-only SQL.

## Database and MCP

`connection-string`, `psql`, `db query`, `db dump`, and `db pull` require
data-plane credentials or a local PostgreSQL client. MCP uses stdio by default:

```bash
byteplus-postgresql-cli mcp serve \
  --workspace-id <workspace-id> \
  --read-only
```

All currently bundled MCP tools are marked read-only, so `--read-only` currently
produces the same tool set as the default mode. It is a guard for future
mutating tools. It does not replace BytePlus IAM permissions or database role
permissions. The `query_read_only` tool has an additional SQL allowlist and
server-enforced read-only transaction.

See `skills/byteplus-postgresql/references/` for detailed commands, provider capabilities, authentication, data-plane access, and workflows.
