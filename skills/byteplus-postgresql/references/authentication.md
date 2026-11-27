# Authentication

## Resolution order

For an invocation, the CLI resolves:

1. Explicit `--region` and `--profile`;
2. `BYTEPLUS_*` environment variables;
3. The selected profile in `~/.byteplus/config.json`;
4. The provider default region `ap-southeast-1`.

Access key and secret key environment variables must be supplied together.
`BYTEPLUS_SESSION_TOKEN` is optional for temporary credentials.

## Console Login

`login` stores a console-login profile and a cached temporary STS credential.
Expired cached credentials are refreshed when possible. `logout` only removes
console-login profiles and never deletes static AK/SK profiles.

For non-interactive execution, prefer environment variables or a static profile;
do not start browser login from an agent or CI job.

## Storage and masking

- Profile file: `~/.byteplus/config.json`
- Login cache: provider-specific cache under the BytePlus configuration root
- Endpoint: `https://aidap.ap-southeast-1.byteplusapi.com`

Status output masks credentials. Never place raw credentials, connection
passwords, or complete database URLs in logs, test fixtures, or documentation.
