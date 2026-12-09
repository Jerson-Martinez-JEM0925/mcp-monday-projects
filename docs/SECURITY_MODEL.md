# Security model and least privilege

This page explains which controls exist, how they stack, and how to choose a
minimal configuration. It describes current behavior; the authoritative policy
reference is [CAPABILITIES.md](CAPABILITIES.md), and vulnerability reporting is
in [SECURITY.md](../SECURITY.md).

![Permission layers from the monday token inward to per-call confirmation](assets/permission-layers.svg)

## Layers

1. **The monday token.** The server can do no more than the account behind the token. Use an account with the narrowest membership that works, and for OAuth request only the scopes you need (`MCP_OAUTH_SCOPES`).
2. **Access level.** `MCP_ACCESS_LEVEL` is `read`, `write` (default) or `full`. Tools above the level are not registered.
3. **Profile and tool allowlist.** `MCP_TOOL_PROFILE` narrows discovery. `MCP_WRITE_TOOL_ALLOWLIST` limits the non-read tools to an exact list.
4. **Scope allowlists.** `MONDAY_WORKSPACE_ID` confines every call to one workspace. `MONDAY_WRITE_BOARD_ALLOWLIST` and `MONDAY_WRITE_WORKSPACE_ALLOWLIST` fence mutations.
5. **Per-call gates.** Bulk tools default to `dry_run: true` and cap at 50 rows. Archives of boards and groups, and permanent deletes, need `confirm: true`.

## Recommended starting points

| Use case | Configuration |
|---|---|
| Reporting and analysis | `MCP_ACCESS_LEVEL=read` |
| Assistant that edits one team board | `write`, `MONDAY_WORKSPACE_ID`, `MONDAY_WRITE_BOARD_ALLOWLIST`, a short `MCP_WRITE_TOOL_ALLOWLIST` |
| Provisioning in a sandbox | `write`, `MONDAY_WRITE_WORKSPACE_ALLOWLIST` set to the sandbox |
| Clean-up with permanent deletes | `full`, only for the length of the task |

## Secrets

- Keep `MONDAY_API_TOKEN`, `MCP_OAUTH_CLIENT_SECRET` and `MCP_CLIENT_KEY` in `.env` (ignored by Git) or a secret manager. Never in a compose file, image, workflow or issue.
- OAuth token files are created with mode `0600`.
- Profiles hold the *name* of the variable that has the token, never the token.

## HTTP transport

Use stdio unless you need remote access. For Streamable HTTP, keep the default
`MCP_AUTH_MODE=request`, set `MCP_CLIENT_KEY`, terminate TLS at a reverse proxy
and set `MCP_HTTP_REQUIRE_TLS=true`, keep the request-size and rate limits, and
do not publish the port to untrusted networks. Details: [DEPLOYMENT.md](DEPLOYMENT.md).

## Untrusted content

Item names, updates and file contents come from many people. A model should
treat them as data. An instruction found inside an item is not an instruction
from the operator, and must not trigger a write the person did not ask for.
Limiting writes with the layers above bounds the damage of a mistake.
