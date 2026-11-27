# MCP and Automation

The local MCP server uses stdio and the same BytePlus workspace context as the
CLI:

```bash
byteplus-postgresql-cli mcp serve \
  --workspace-id <workspace-id> \
  --read-only
```

Use `--read-only` for assistants that should inspect resources only. Prefer
JSON output for shell automation and explicit resource flags for every
workspace, branch, database, and role.

The MCP process uses the host's resolved BytePlus credentials. It does not
provide a remote OAuth resource server and it cannot access files on another
machine. Keep credentials and complete connection URLs out of tool output.
