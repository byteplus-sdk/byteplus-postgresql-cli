# Diagnostics

## Authentication

Run `status --output json` first. Distinguish missing credentials, invalid
credentials, authorization failures, invalid region, missing resources, and
database connection errors. An HTTP response with an API error body proves the
gateway was reached; it does not prove that the selected identity is valid.

## Resource and operation state

Use `workspaces get`, `branches get`, `computes get`, `endpoints list`, and
`operations list` to verify state. For asynchronous changes, wait for the
operation to reach a terminal status before retrying.

## Database

Check the resolved database, role, endpoint, and local `psql`/`pg_dump`
versions. Keep the original provider error in diagnostics; do not replace it
with a generic login failure.
