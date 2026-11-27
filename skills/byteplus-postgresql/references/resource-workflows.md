# Resource Workflows

## Read before write

1. Run `status` and identify the effective region/profile.
2. List or inspect the target workspace and branch.
3. Resolve compute, database, role, and endpoint IDs explicitly.
4. Execute one change.
5. Re-read the resource and inspect any asynchronous operation.

## Lifecycle

- `workspaces stop` makes the workspace unavailable and is not an innocuous
  configuration update.
- `branches restart` and `computes restart` can interrupt connections.
- `branches restore` and workspace deletion affect data availability and require
  a verified target.

Use `--yes` only in a non-interactive flow after recording the target ID and
expected cascade impact.

## Network

BytePlus AIDAP exposes workspace VPC settings, PostgreSQL access-control lists,
and the BytePlus VPC service for VPC/subnet discovery.

- `network get` / `network update` read and change a workspace's VPC, subnet,
  and internet protocol. Both need a workspace; `update` also needs a branch.
- `network vpcs list` lists VPCs visible to the caller. The owner account comes
  from `--vpc-owner-id`, else the STS caller account, else the workspace's
  `AccountId` when `--workspace-id` is passed.
- `network subnets list --vpc-id <vpc-id>` lists subnets and validates that the
  VPC exists before the listing call.

Use the VPC/subnet listings to discover IDs, then pass them to `network update`.
Do not assume Volcengine VPC flags or resource IDs are portable.
