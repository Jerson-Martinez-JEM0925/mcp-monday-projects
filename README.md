# mcp-monday-projects

[![CI](https://github.com/jersonmartinez/mcp-monday-projects/actions/workflows/ci.yaml/badge.svg)](https://github.com/jersonmartinez/mcp-monday-projects/actions/workflows/ci.yaml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8.svg?logo=go)](go.mod)
[![Docker](https://img.shields.io/badge/Docker--first-2496ED.svg?logo=docker&logoColor=white)](Dockerfile)

**English** · [Español](README.es.md) · [Project site](https://jersonmartinez.github.io/mcp-monday-projects/)

A high-performance, Docker-first [Model Context Protocol](https://modelcontextprotocol.io/) server for monday.com, written in Go. It works with any MCP client that supports the stdio transport.

## Features

- **120 typed MCP tools** (112 at the default access level, plus 8 permanent deletes at `full`) across workspaces, boards, groups, columns, items, bulk operations, users and teams, updates, tags, reports, dependency management, verification, and program-scale rollups — plus 4 reusable prompts.
- **Validated writes** — friendly column values (`"Done"`, `"2026-10-01"`, `[user_id]`) are checked against the live board schema and converted to monday JSON before any mutation. See [docs/COLUMN_VALUES.md](docs/COLUMN_VALUES.md).
- **Safe by construction** — archive by default, permanent deletes only at `MCP_ACCESS_LEVEL=full` with `confirm: true`, `confirm` gates on board/group archive, bulk operations capped at 50 rows with `dry_run: true` by default and all-or-nothing validation.
- **Access levels and write policy** — `MCP_ACCESS_LEVEL=read|write|full` decides which tools exist; `MCP_WRITE_TOOL_ALLOWLIST` can narrow the exposed non-read tools without hiding reads; `MONDAY_WORKSPACE_ID` confines the server to one workspace; board and workspace allowlists fence mutations. See [docs/CAPABILITIES.md](docs/CAPABILITIES.md).
- **Model-facing instructions** — the server advertises concise source-of-truth and pagination guidance to MCP clients; set `MCP_SERVER_INSTRUCTIONS` to replace it (up to 4000 characters).
- **Operational reports** — summary, workload, overdue, stale, standup, 0–100 health score, Markdown/CSV export, workspace overview. See [docs/REPORTS.md](docs/REPORTS.md).
- **Board templates** — `provision_board_from_template` builds DevOps, incident, release, or project boards with typed columns, ordered groups, and validated seed items in one call.
- **Self-describing** — `list_tool_catalog` returns every tool with category, capability, and read-only/destructive hints; MCP annotations are set on every tool.
- **Docker-first transports** — stdio remains the default; optional stateless Streamable HTTP exposes `/healthz`, `/readyz`, and `/mcp`. HTTP defaults to per-request bearer credentials and supports cached token validation, client-key checks, request-size limits, per-client rate limits, and optional TLS enforcement for reverse-proxy deployments.
- **Reproducible real-account smoke suite** — see [docs/SMOKE.md](docs/SMOKE.md).

## Quick start

```bash
cp .env.example .env
# Set MONDAY_API_TOKEN in .env
make validate
make tools          # list the registered tools
make probe TOOL=get_me
make run            # stdio server for an MCP client
```

Only Docker and Docker Compose are required on the host. Go, tests, formatting, and runtime execution are containerized through the Makefile. A prebuilt multi-arch image is published on each release as `ghcr.io/jersonmartinez/mcp-monday-projects:<version>`. MCP client configuration is in [docs/SETUP.md](docs/SETUP.md#mcp-client-configuration); a task-oriented walkthrough is in [docs/USAGE.md](docs/USAGE.md).

## Tool catalog

| Category | Tools |
|---|---|
| Diagnostics | `server_info`, `list_tool_catalog`, `search_tools`, `get_operational_metrics`, `get_me`, `get_api_status` |
| Workspaces | `list_workspaces`, `get_workspace`, `create_workspace`, `list_folders`, `create_folder` |
| Boards | `list_boards`, `get_board`, `get_board_schema`, `create_board`, `update_board`, `archive_board`, `duplicate_board`, `add_board_subscribers`, `list_board_templates`, `provision_board_from_template` |
| Groups | `list_board_groups`, `create_group`, `update_group`, `duplicate_group`, `archive_group` |
| Columns | `list_board_columns`, `create_column`, `update_column`, `describe_column_formats` |
| Items — read | `list_items`, `list_group_items`, `search_items`, `find_items_by_column_values`, `find_item_by_text`, `get_item`, `get_items`, `list_subitems`, `get_item_dependencies`, `verify_item_columns`, `validate_column_values`, `list_item_assets` |
| Items — write | `create_item`, `create_subitem`, `update_item_column_values`, `set_item_status`, `set_item_date`, `set_item_dependencies`, `assign_item_people`, `rename_item`, `move_item`, `move_item_to_board`, `duplicate_item`, `archive_item` |
| Bulk | `bulk_update_items`, `bulk_create_items`, `import_board_table`, `bulk_move_items`, `bulk_archive_items`, `bulk_create_updates`, `bulk_set_people`, `bulk_set_dates` |
| People | `list_users`, `search_users`, `get_user`, `list_teams` |
| Collaboration | `list_item_updates`, `list_board_updates`, `create_update`, `reply_to_update`, `like_update`, `notify_user`, `list_update_assets` |
| Tags | `list_tags`, `create_or_get_tag` |
| Permanent deletes (`full` only) | `delete_item`, `delete_group`, `delete_board`, `delete_column`, `delete_update`, `delete_folder`, `delete_workspace`, `delete_automation` |
| Automations and workflows | `list_automations`, `create_automation`, `manage_automation`, `get_automation_statistics`, `list_automation_runs`, `run_board_automation`, `complete_item`, `handoff_item` |
| Reports | `board_flow_metrics`, `board_summary`, `board_progress_report`, `column_distribution`, `workload_report`, `overdue_items`, `stale_items`, `daily_standup`, `board_health_report`, `timeline_dependency_preview`, `subitems_status_rollup`, `export_board_markdown`, `export_board_csv`, `workspace_overview` |

Full reference with modes and capabilities: [docs/TOOLS.md](docs/TOOLS.md).

## Safe by design

![Permission layers](docs/assets/permission-layers.svg)

A call passes the monday token, the access level, the tool profile and
allowlists, the workspace and board fences, and finally per-call `dry_run` and
`confirm` gates. Start with `MCP_ACCESS_LEVEL=read` and add only what you need.
See [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) and
[docs/WORKFLOWS.md](docs/WORKFLOWS.md).

## Configuration

| Variable | Required | Default | Purpose |
|---|---:|---|---|
| `MONDAY_API_TOKEN` | yes | — | monday.com API token |
| `MONDAY_API_VERSION` | no | `2026-07` | Value sent in the `API-Version` header |
| `MONDAY_API_URL` | no | `https://api.monday.com/v2` | Monday GraphQL endpoint (HTTPS only) |
| `MCP_HTTP_TIMEOUT` | no | `15s` | Outbound request timeout |
| `MCP_MAX_RESPONSE_BYTES` | no | `4194304` | Response size limit |
| `MCP_MAX_RETRIES` | no | `2` | Bounded retries for transient read failures; mutations are never retried automatically |
| `MCP_BULK_MAX_CONCURRENCY` | no | `4` | Worker limit for independent rows inside bulk mutations (1–10) |
| `MONDAY_WORKSPACE_ID` | no | — | Confine every read and write to this workspace ID; see [workspace scope](docs/CAPABILITIES.md#workspace-scope) |
| `MCP_ACCESS_LEVEL` | no | `write` | `read` (read tools only), `write` (create/update/archive), or `full` (also permanent deletes); `MCP_READ_ONLY` was removed in v1.0.0 |
| `MCP_TOOL_PROFILE` | no | `full` | Discovery profile: `full`, `read_only`, `developer`, `devops`, or `project_manager`; access levels and write allowlists still enforce policy |
| `MCP_SERVER_INSTRUCTIONS` | no | built-in | Replace the model-facing server instructions; maximum 4000 characters |
| `MCP_WRITE_TOOL_ALLOWLIST` | no | empty | Comma-separated exact names of non-read tools to expose; empty preserves current behavior, read tools are unaffected |
| `MONDAY_WRITE_BOARD_ALLOWLIST` | no | — | Comma-separated board IDs allowed for mutations |
| `MONDAY_WRITE_WORKSPACE_ALLOWLIST` | no | — | Comma-separated workspace IDs allowed for board/folder creation |
| `MCP_REPORT_MAX_ITEMS` | no | `500` | Items loaded per report (1–5000) |
| `MCP_LOG_LEVEL` | no | `info` | stderr log level: `debug`, `info`, `warn`, `error` |
| `MCP_TRANSPORT` | no | `stdio` | `stdio` or stateless `streamable-http` |
| `MCP_HTTP_HOST` | no | `127.0.0.1` | HTTP listen host; set explicitly to `0.0.0.0` in Docker when needed |
| `MCP_HTTP_PORT` | no | `8080` | HTTP listen port |
| `MCP_HTTP_PATH` | no | `/mcp` | Streamable HTTP endpoint path |
| `MCP_AUTH_MODE` | no | `env` for stdio, `request` for HTTP | `request` reads a bearer token from every MCP request; HTTP `env` requires explicit shared-token opt-in |
| `MCP_ALLOW_SHARED_TOKEN` | no | `false` | Required `true` only for HTTP plus `MCP_AUTH_MODE=env` |
| `MCP_CLIENT_KEY` | no | — | Optional shared client key required as `X-MCP-Client-Key` |
| `MCP_ALLOWED_TOKEN_PREFIXES` | no | empty | Comma-separated bearer prefixes; empty allows any Monday token |
| `MCP_MAX_REQUEST_BYTES` | no | `10485760` | Maximum Streamable HTTP request body (1 KiB–128 MiB) |
| `MCP_HTTP_RATE_LIMIT_RPM` | no | `120` | Per-client HTTP requests per minute; `0` disables the limiter |
| `MCP_HTTP_REQUIRE_TLS` | no | `false` | Reject plaintext non-loopback requests unless terminated as HTTPS or forwarded with `X-Forwarded-Proto: https` |
| `MCP_HTTP_VALIDATE_TOKEN` | no | `true` | Validate HTTP bearer tokens against monday with a short fingerprint-keyed cache |
| `MCP_PROFILE` | no | — | Load `profiles/<name>.env`, a pinned target (token reference, workspace, access level, allowlists); see [profiles](docs/CAPABILITIES.md#profiles) |
| `MCP_PROFILES_DIR` | no | `/profiles` in the image | Directory that holds profile files |
| `MONDAY_API_TOKEN_ENV` | no | — | In a profile: the NAME of the variable holding that account's token (profiles never contain the token itself) |
| `MCP_OAUTH_CLIENT_ID` / `MCP_OAUTH_CLIENT_SECRET` | for OAuth login | — | Monday OAuth 2.1 application credentials; keep the secret outside Git |
| `MCP_OAUTH_REDIRECT_URI` | for OAuth login | localhost callback | Registered OAuth callback URL |
| `MCP_OAUTH_TOKEN_FILE` | for OAuth stdio | — | Per-user 0600 OAuth token-pair file |

See [docs/SETUP.md](docs/SETUP.md) for token handling and API versioning. Confirm the stable version against Monday's [versioning documentation](https://developer.monday.com/api-reference/docs/api-versioning) before upgrades.

## Architecture

```text
MCP tools → application services → domain models → monday port → GraphQL transport
```

| Package | Responsibility |
|---|---|
| `cmd/mcp-server` | Entrypoint: configuration, logging to stderr, stdio and Streamable HTTP transports |
| `internal/mcpserver` | Tool registry, typed inputs/outputs, annotations, prompts, HTTP hardening, operational metrics |
| `internal/application` | Use cases: input validation, write policy, dry-run planning, bounded bulk concurrency, provisioning, report snapshots |
| `internal/domain` | Provider-neutral types, column-value validation, templates, pure report calculations |
| `internal/monday` | GraphQL adapter: queries, JSON encoding, typed errors, read-only retries, circuit breakers, limits |
| `internal/config` | Validated environment configuration |

The protocol layer never builds GraphQL.

![Architecture: MCP client, server layers and the monday.com API](docs/assets/architecture.svg) Decisions are recorded in [docs/adr](docs/adr/README.md).

## Make targets

```text
make help             Show targets
make build            Build the runtime image (mcp-monday-projects:local)
make run              Run the stdio MCP server
make up / down / logs Start, stop and follow the Compose service
make test             Run Go tests in Docker
make race             Run race-enabled tests in Docker
make fmt / fmt-check  Format / verify gofmt in Docker
make vet              Run go vet in Docker
make coverage         Enforce >= 80% coverage on application and monday
make lint             YAML, shell, Markdown and doc-link lint (as PR Checks)
make validate         Full local validation (build, test, race, fmt-check, vet, coverage, lint)
make tools            List registered tools
make probe            Call one tool: make probe TOOL=get_me ARGS='{}'
make smoke            Real-account smoke suite on a sandbox board
make smoke-provision  Create a template board in a sandbox workspace
make docs-tools       Regenerate the catalog in docs/TOOLS.md
make wiki-preview     Build the Wiki pages from docs/ into ./wiki_out
make clean            Remove local images and Compose resources
```

The server is built with the pinned Go 1.27.4 toolchain image; `go.mod`
requires Go 1.27 or later.

## Documentation

| Document | Content |
|---|---|
| [docs/SETUP.md](docs/SETUP.md) | Token, versioning, MCP client configuration, validation |
| [docs/WORKFLOWS.md](docs/WORKFLOWS.md) | Safe board, item and project recipes and approval boundaries |
| [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) | Permission layers, least privilege, secrets, HTTP hardening |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Image pinning, hardened container flags, Streamable HTTP, rollback |
| [docs/LLM_GUIDE.md](docs/LLM_GUIDE.md) | Conventions for models and agent builders |
| [docs/es](docs/es/README.md) | Spanish documentation |
| [docs/USAGE.md](docs/USAGE.md) | Task-oriented guide: find, read, write, bulk, reports, templates |
| [docs/UPDATE_FORMATTING.md](docs/UPDATE_FORMATTING.md) | Monday update HTML formatting, sanitization and verification |
| [docs/TOOLS.md](docs/TOOLS.md) | Generated tool reference, conventions, examples, prompts |
| [docs/COLUMN_VALUES.md](docs/COLUMN_VALUES.md) | Accepted value formats and rejection rules |
| [docs/CAPABILITIES.md](docs/CAPABILITIES.md) | Capability matrix, access levels, profiles, workspace scope, write policy |
| [docs/REPORTS.md](docs/REPORTS.md) | Report semantics and health score |
| [docs/SMOKE.md](docs/SMOKE.md) | Real-account smoke suite |
| [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | Every startup, policy and validation error with its fix |
| [docs/RELEASING.md](docs/RELEASING.md) | Automated versioning, releases, tags and the GHCR image |
| [docs/adr](docs/adr/README.md) | Architecture decision records |
| [CHANGELOG.md](CHANGELOG.md) | Release notes |

## Collaboration

- Start work from an issue in [Project #12](https://github.com/users/jersonmartinez/projects/12).
- Create an epic when work spans more than one issue.
- Every new tool requires tests and documentation in the same PR; `TestEveryToolIsDocumented` enforces the catalog.
- Use Conventional Commits and open PRs ready for review.
- `AGENTS.md` is the canonical instruction file. This repository intentionally does not use `CLAUDE.md`.

See [CONTRIBUTING.md](CONTRIBUTING.md), [GOVERNANCE.md](GOVERNANCE.md), and [SECURITY.md](SECURITY.md) for project policies.

## License

MIT. See [LICENSE](LICENSE).
