# Contributing

Thanks for your interest in contributing to BytePlus PostgreSQL CLI.

## Development setup

Requirements:

- Go 1.25 or newer
- Node.js 20 or newer
- npm 8 or newer

Run the local checks before opening a pull request:

```bash
make fmt
make vet
make test
make test-npm
make release-dry
```

The CLI uses the module path `github.com/byteplus-sdk/byteplus-postgresql-cli`.
Keep changes focused and preserve the existing command, output, and resource
scoping contracts.

## Pull requests

Pull requests should:

- explain the user-visible behavior or bug being changed;
- include focused tests for changed behavior;
- update README or command reference documentation when the CLI contract changes;
- avoid including credentials, connection URLs, generated binaries, or cloud
  environment details;
- keep unrelated formatting or refactoring out of the change.

For command changes, check positional argument validation, JSON output, error
messages, destructive-operation confirmation, and capability manifest
consistency.

## Commit and review expectations

Use a clear imperative commit subject. Reviewers may ask for changes that
preserve backward compatibility, improve error messages, or add coverage for
non-interactive execution.

## Reporting issues

Use GitHub Issues for reproducible bugs and feature requests. Do not include
secrets or sensitive resource identifiers in public issues.
