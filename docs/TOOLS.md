# Tool reference

Every tool speaks typed JSON: inputs are validated by JSON Schema before the
handler runs, and every result carries `structuredContent` that matches the
tool's output schema. Errors are returned as tool results with `isError: true`
and an actionable message; the token and raw API payloads are never echoed.

## Conventions

| Convention | Behavior |
|---|---|
| IDs | monday IDs are numeric strings (`"1234567890"`). Non-numeric IDs are rejected before any API call. |
| Pagination | List tools take `limit` (bounded, default 25) and `page`; item tools return a `cursor` and `has_more`. Pass the cursor back to continue. |
| Column values | Write tools accept friendly values (`"Done"`, `"2026-10-01"`, `[user_id]`) and validate them against the board schema. See [COLUMN_VALUES.md](COLUMN_VALUES.md). Item reads request monday's `CALCULATED` capability, so rollup values are included when the account and board expose them. |
| Safe writes | Destructive verbs archive by default (restorable from monday); `archive_board` and `archive_group` require `confirm: true`. Permanent `delete_*` tools exist only at `MCP_ACCESS_LEVEL=full` and require `confirm: true`. |
| Bulk | Bulk tools accept at most 50 rows and default to `dry_run: true`. A bulk update writes nothing if any row is invalid. |
| Workspace scope | `MONDAY_WORKSPACE_ID=<id>` confines every read and write to one workspace; `workspace_id` arguments default to it. See [CAPABILITIES.md](CAPABILITIES.md#workspace-scope). |
| Access level | `MCP_ACCESS_LEVEL=read\|write\|full` decides which tools are registered. See [CAPABILITIES.md](CAPABILITIES.md#access-levels). |
| Write policy | `MONDAY_WRITE_BOARD_ALLOWLIST` / `MONDAY_WRITE_WORKSPACE_ALLOWLIST` restrict mutations. See [CAPABILITIES.md](CAPABILITIES.md). |
| Annotations | Each tool advertises MCP `readOnlyHint`, `destructiveHint`, `idempotentHint`, and `openWorldHint` so clients can gate confirmations. |

## Catalog

<!-- tools:begin -->

_120 tools, generated from `list_tool_catalog`._

### Diagnostics

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `get_api_status` | read | `account.read` | Return monday's remaining per-minute complexity budget, reset time, and the API version that served the request. |
| `get_me` | read | `account.read` | Return the user and account behind the configured token (connectivity check). Never returns the token. |
| `get_operational_metrics` | read | `account.read` | Return privacy-safe aggregate tool latency, error, and rate-limit counters. Arguments, content, tokens, and error messages are never stored. |
| `list_tool_catalog` | read | `account.read` | List every registered tool with its category, read-only/destructive hints, and required capability. Optionally filter by category. |
| `oauth_status` | read | `account.read` | Report which credential this server uses (API token, per-user OAuth token file, or per-request bearer) and, for OAuth, its expiry, scopes and region. Never returns token values; read the file only, no network call. |
| `quality_diagnostics` | read | `account.read` | Inspect the effective catalog for missing metadata and report read/write/destructive counts without exposing secrets. |
| `search_tools` | read | `account.read` | Search the registered catalog by keyword and return compact capability metadata without large input/output schemas. |
| `server_info` | read | `account.read` | Return safe server metadata: version, runtime, API version, tool count, the active profile (MCP_PROFILE), the access level (MCP_ACCESS_LEVEL), the effective write policy (allowlists), and the workspace scope (MONDAY_WORKSPACE_ID) with its resolved name. |

### Workspaces and folders

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `create_folder` | write | `workspaces.write` | Create a folder in a workspace (workspace must be allowed by the write policy). |
| `create_workspace` | write | `workspaces.write` | Create a workspace. Refused while a write allowlist is configured. |
| `get_workspace` | read | `workspaces.read` | Get one workspace by ID. |
| `list_folders` | read | `workspaces.read` | List folders, optionally within one workspace. |
| `list_workspaces` | read | `workspaces.read` | List visible monday.com workspaces with pagination and kind/state filters. |

### Boards and templates

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `add_board_subscribers` | write | `boards.write` | Subscribe users to a board as subscribers or owners. |
| `archive_board` | write · archive | `boards.write` | Archive (never delete) a board. Requires confirm=true. |
| `create_board` | write | `boards.write` | Create a board in a workspace. Boards created here become writable for this server session even under an allowlist. |
| `duplicate_board` | write | `boards.write` | Duplicate a board's structure, optionally with items and updates, into a workspace/folder. |
| `get_board` | read | `boards.read` | Get one monday.com board by ID. |
| `get_board_schema` | read | `boards.read` | Get a board's full structure: columns (with status/dropdown labels), groups, owners, subscribers, and tags, plus the status/date/people columns reports will use. |
| `list_board_templates` | read | `boards.read` | List the built-in board blueprints (devops, incident, release, project) with their groups and typed columns. |
| `list_boards` | read | `boards.read` | List boards with pagination and workspace/state/kind filters, including item counts and URLs. |
| `provision_board_from_template` | write | `boards.write` | Create a ready-to-use board from a template in one call: typed columns with labels, ordered groups, and optional validated seed items. Additive only; nothing is deleted. |
| `update_board` | write | `boards.write` | Rename a board or change its description. |

### Groups

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `archive_group` | write · archive | `groups.write` | Archive (never delete) a group and its items. Requires confirm=true. |
| `create_group` | write | `groups.write` | Create a group, optionally positioned before/after another group. |
| `duplicate_group` | write | `groups.write` | Duplicate a group together with its items. |
| `list_board_groups` | read | `groups.read` | List groups in a monday.com board. |
| `update_group` | write | `groups.write` | Change a group's title, color, or position. |

### Columns

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `create_column` | write | `columns.write` | Create a typed column; status and dropdown columns accept initial labels. |
| `describe_column_formats` | read | `columns.read` | Describe the friendly value formats accepted per column type by every write tool, and which types are read-only. |
| `list_board_columns` | read | `columns.read` | List columns in a monday.com board, including settings such as status labels. |
| `update_column` | write | `columns.write` | Rename a column and/or change its description. |

### Items — read and search

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `find_item_by_text` | read | `items.read` | Find visible items whose name or selected text, link, or long-text columns contain a string. |
| `find_items_by_column_values` | read | `items.read` | Find items whose columns exactly match given display values (e.g. status=Done and environment=prod). |
| `get_item` | read | `items.read` | Get one item with its board, group, creator, column values, and subitems. |
| `get_item_context` | read | `items.read` | Return a compact item projection with derived status, owner, priority, due date, age, and missing signals. |
| `get_item_dependencies` | read | `items.read` | Read the dependency column and return both items this item depends on and items that depend on it. |
| `get_items` | read | `items.read` | Get up to 100 items by ID in one request. |
| `item_integration_payload` | read | `items.read` | Build a stable idempotent payload for synchronizing a Monday item with GitHub, n8n, or another system. |
| `list_group_items` | read | `items.read` | Read one cursor page of items in a single group. |
| `list_item_assets` | read | `items.read` | List file metadata attached to an item, file columns, gallery, and current-version update attachments. Expiring URLs are hidden unless include_urls=true. |
| `list_items` | read | `items.read` | Read one cursor page of board items with column values; pass the returned cursor to continue. Supports server-side filter rules. |
| `list_items_all` | read | `items.read` | Load all visible board items up to explicit max_items/max_pages bounds and report truncation warnings. |
| `list_subitems` | read | `items.read` | List the subitems of an item. |
| `search_items` | read | `items.read` | Search a board for items whose name contains text, optionally combined with filter rules (status any_of, date within_the_next, etc.). |
| `search_items_all` | read | `items.read` | Search all visible items with a bounded result set and explicit truncation metadata. |
| `validate_column_values` | read | `items.read` | Dry-run: validate friendly column values against a board schema and return the exact monday JSON that a write would send, or per-column issues. |
| `verify_item_columns` | read | `items.read` | Compare expected values with persisted board values and report every difference and unreadable column. |

### Items — write

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `archive_item` | write · archive | `items.write` | Archive (never delete) a monday.com item; it can be restored from monday's archive. |
| `assign_item_people` | write | `items.write` | Assign users or teams to an item's people column (auto-detected); an empty list clears it. |
| `create_item` | write | `items.write` | Create an item; column values are validated by type against the board schema before monday is called. |
| `create_subitem` | write | `items.write` | Create a subitem under a parent item; values are validated against the subitems board. |
| `duplicate_item` | write | `items.write` | Duplicate an item, optionally with its updates. |
| `move_item` | write | `items.write` | Move a monday.com item to another group. |
| `move_item_to_board` | write | `items.write` | Move an item to a group on another board (both boards must be writable). |
| `rename_item` | write | `items.write` | Rename an item. |
| `set_item_date` | write | `items.write` | Set or clear a date on an item; the date column is auto-detected (prefers due/deadline). |
| `set_item_dependencies` | write | `items.write` | Add, remove, or replace dependency links after validating that referenced items exist on the same board. |
| `set_item_status` | write | `items.write` | Set a status label on an item; the status column is auto-detected and the label is validated. |
| `update_item_column_values` | write | `items.write` | Update several column values of an item in one mutation, after typed validation. |

### Bulk operations

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `bulk_archive_items` | write · archive | `items.write` | Archive (never delete) up to 50 items. dry_run defaults to true. |
| `bulk_create_items` | write | `items.write` | Validate and create up to 50 items. dry_run defaults to true; duplicate names in the batch and any invalid row stop the write. |
| `bulk_create_updates` | write | `items.write` | Publish one update per item with per-item results; dry_run defaults to true. |
| `bulk_move_items` | write | `items.write` | Move up to 50 items to a group. dry_run defaults to true. |
| `bulk_set_dates` | write | `items.write` | Validate and set date values for up to 50 items with persisted-value warnings. |
| `bulk_set_people` | write | `items.write` | Validate and set people values for up to 50 items with the normal dry-run safety gate. |
| `bulk_update_items` | write | `items.write` | Validate and apply column values to up to 50 items. dry_run defaults to true; nothing is written if any row is invalid. |
| `import_board_table` | write | `items.write` | Import CSV or Markdown rows as items with the same validation and dry_run-first behavior as bulk_create_items. |

### Users and teams

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `get_user` | read | `people.read` | Get one user by ID. |
| `list_teams` | read | `people.read` | List teams with their members. |
| `list_users` | read | `people.read` | List account users (name, email, title, kind, status, teams) with pagination. |
| `search_users` | read | `people.read` | Find users by partial name or exact email — handy to resolve IDs before assign_item_people. |

### Updates and notifications

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `add_file_to_column` | write | `collaboration.write` | Attach a file to a file-type column of an item. Pass the file contents base64-encoded in content_base64. |
| `add_file_to_update` | write | `collaboration.write` | Attach a file to an update (comment). Pass the file contents base64-encoded in content_base64; the server never reads a client path. Pass item_id (the item that owns the update); it is required when a write allowlist or workspace scope is configured. |
| `board_activity_summary` | read | `collaboration.read` | Summarize recent board updates by author and reply volume for standups and audits. |
| `create_update` | write | `collaboration.write` | Post an update (comment) on an item. |
| `edit_update` | write | `collaboration.write` | Replace an existing update body in place; the update must belong to the supplied item. |
| `item_activity_summary` | read | `collaboration.read` | Summarize an item's update activity by author and reply count, including the latest update timestamp. |
| `like_update` | write | `collaboration.write` | Like an update. |
| `list_board_updates` | read | `collaboration.read` | List the most recent updates across a board — an activity feed. |
| `list_item_updates` | read | `collaboration.read` | List an item's updates (comments) with replies and authors. |
| `list_update_assets` | read | `collaboration.read` | List file metadata attached to an update. Pass item_id when known so ownership and workspace scope are verified. |
| `notify_user` | write | `collaboration.write` | Send a monday bell notification to a user about an item or update. |
| `reply_to_update` | write | `collaboration.write` | Reply to an existing update. |

### Tags

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `create_or_get_tag` | write | `tags.write` | Return an existing tag by name or create it; use its ID in a tags column. |
| `list_tags` | read | `tags.read` | List account public tags. |

### Reports

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `board_flow_metrics` | read | `reports.read` | Project execution statistics: throughput proxy, WIP by status/group, bottlenecks, workload, overdue/stale work, completion ratio, and aging/cycle-time approximations. |
| `board_health_report` | read | `reports.read` | Score a board 0-100 (grade A-D) from overdue, blocked, stale, and unassigned work, with explained signals and Markdown. |
| `board_progress_report` | read | `reports.read` | Roll up planned and spent numeric effort by status and optional phase, including item and effort percentages. |
| `board_risk_report` | read | `reports.read` | Return a compact, actionable risk view with due-soon, overdue, blocked, and unassigned items plus a 0-100 score. |
| `board_summary` | read | `reports.read` | Summarize a board: items per group and status, completion %, overdue, blocked, and unassigned open work. |
| `column_distribution` | read | `reports.read` | Count items by the display value of any column (priority, environment, owner, ...). |
| `daily_standup` | read | `reports.read` | Standup digest for the last N hours: completed, in motion, blocked, and overdue, plus ready-to-paste Markdown. |
| `export_board_csv` | read | `reports.read` | Export a board as RFC 4180 CSV (item id, name, group, updated_at, then columns). |
| `export_board_markdown` | read | `reports.read` | Export a board as Markdown tables grouped by group. |
| `find_blocked_items` | read | `reports.read` | Find items whose status indicates blocked, stuck, or stopped work. |
| `find_due_soon_items` | read | `reports.read` | Find open items due within a configurable number of days, ordered by due date. |
| `find_unassigned_items` | read | `reports.read` | Find open items without an owner, making staffing gaps explicit instead of silently treating unreadable owners as empty. |
| `overdue_items` | read | `reports.read` | List open items whose due date has passed, most late first, with days late. |
| `stale_items` | read | `reports.read` | List open items with no update for N days (default 14). |
| `subitems_status_rollup` | read | `reports.read` | Summarize subitem status counts for several parent items in one bounded read. |
| `timeline_dependency_preview` | read | `reports.read` | Preview the date shift for directly dependent items without writing any timeline. |
| `workload_report` | read | `reports.read` | Open, done, overdue, and blocked items per assignee of the owner column. |
| `workspace_overview` | read | `reports.read` | Overview of a workspace: active boards (excluding subitem boards), item totals, and URLs. |

### Automations and workflows

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `complete_item` | write | `automation.write` | Validate and execute a completion workflow: set a Done-like status, optionally move to a closing group, and optionally post a completion update. Multi-step, auditable, and dry-run by default. |
| `create_automation` | write | `automation.write` | Create a native monday board automation from a template reference or expert-authored workflow JSON. Uses monday's preview workflow API, is dry-run by default, and never accepts embedded credential secrets. |
| `get_automation_statistics` | read | `automation.read` | Aggregate native automation success/failure totals or per-entity breakdowns. Uses monday's versioned automation statistics API. |
| `handoff_item` | write | `automation.write` | Transfer ownership to resolved monday users, optionally change workflow status, and post a handoff update in one guarded multi-step workflow. Dry-run by default. |
| `list_automation_runs` | read | `automation.read` | Read one bounded offset page of native automation/workflow execution history with state counts. |
| `list_automations` | read | `automation.read` | List native monday board automations with active state and provider configuration. Uses the API version where board_automations is available; some legacy automations may be read-only. |
| `manage_automation` | write | `automation.write` | Activate or deactivate a native automation after verifying it belongs to the board. Use delete_automation only when permanent removal is explicit. |
| `run_board_automation` | write | `automation.write` | Evaluate deterministic workflow rules against a bounded board snapshot and optionally apply status/column updates, moves, and updates/comments. This complements native monday automations and is dry-run by default. |

### Permanent deletes (MCP_ACCESS_LEVEL=full)

| Tool | Mode | Capability | Description |
|---|---|---|---|
| `delete_automation` | full · permanent delete | `automation.delete` | PERMANENTLY delete a native automation after verifying board ownership (MCP_ACCESS_LEVEL=full). Requires confirm=true; prefer manage_automation action=deactivate. |
| `delete_board` | full · permanent delete | `boards.delete` | PERMANENTLY delete a board (MCP_ACCESS_LEVEL=full). Requires confirm=true; prefer archive_board. |
| `delete_column` | full · permanent delete | `columns.delete` | PERMANENTLY delete a column and all of its values (MCP_ACCESS_LEVEL=full). Requires confirm=true. The name column cannot be deleted. |
| `delete_folder` | full · permanent delete | `workspaces.delete` | PERMANENTLY delete a workspace folder and the boards inside it (MCP_ACCESS_LEVEL=full). Requires confirm=true. |
| `delete_group` | full · permanent delete | `groups.delete` | PERMANENTLY delete a group and all of its items (MCP_ACCESS_LEVEL=full). Requires confirm=true; prefer archive_group. |
| `delete_item` | full · permanent delete | `items.delete` | PERMANENTLY delete an item or subitem (MCP_ACCESS_LEVEL=full). Requires confirm=true; prefer archive_item to keep it restorable. |
| `delete_update` | full · permanent delete | `updates.delete` | PERMANENTLY delete an update or reply of an item (MCP_ACCESS_LEVEL=full). Requires confirm=true and the owning item_id. |
| `delete_workspace` | full · permanent delete | `workspaces.delete` | PERMANENTLY delete a workspace and everything in it (MCP_ACCESS_LEVEL=full). Requires confirm=true. Refused when MONDAY_WORKSPACE_ID or a write allowlist is set. |

<!-- tools:end -->

### Response quality and integration tools

These read-only tools add bounded, automation-friendly projections without changing existing tool responses:

| Tool | Purpose |
|---|---|
| `list_items_all` | Load a bounded board snapshot with pages, truncation, and warnings. |
| `search_items_all` | Search visible items and report whether more results exist. |
| `get_item_context` | Summarize status, priority, owner, due date, age, and missing signals. |
| `find_due_soon_items` | Find work due within a configurable horizon. |
| `find_unassigned_items` | Find visible work without an owner. |
| `find_blocked_items` | Find statuses that indicate blocked or stuck work. |
| `board_risk_report` | Produce a 0–100 risk score and actionable item groups. |
| `item_activity_summary` | Aggregate update authors, replies, and latest activity. |
| `board_activity_summary` | Aggregate the board's recent update feed for standups. |
| `item_integration_payload` | Build a stable external key, correlation ID, and idempotency key for sync workers. |
| `quality_diagnostics` | Check catalog metadata and effective read/write/destructive counts. |

Aggregations are bounded by `max_items` and return `truncated`/`warnings` instead of implying completeness. They are read-only and safe to call from a reconciliation worker.

## Prompts

| Prompt | Arguments | Purpose |
|---|---|---|
| `board_health_review` | `board_id` | Runs the health and workload reports and proposes up to five concrete, validated actions. |
| `standup_digest` | `board_id` | Builds a team standup from `daily_standup` and the board update feed. |
| `automation_health_review` | `board_id` | Reviews native automation configuration, outcome statistics, and failure history before recommending reversible control actions. |
| `flow_metrics_review` | `board_id` | Explains throughput, bottlenecks, WIP, aging, workload, proxy caveats, and evidence-backed dry-run-first next actions. |

## Examples

Search open work in a group and move it:

```json
{"name": "search_items", "arguments": {"board_id": "1234567890", "text": "pipeline",
  "filter": {"rules": [{"column_id": "status", "compare_value": [2], "operator": "any_of"}]}}}
```

Validate before writing (no API mutation):

```json
{"name": "validate_column_values", "arguments": {"board_id": "1234567890",
  "column_values": {"status": "Done", "due_date": "2026-10-01", "owner": ["12345678"], "estimate": 5}}}
```

Plan a bulk update, then apply it:

```json
{"name": "bulk_update_items", "arguments": {"board_id": "1234567890",
  "updates": [{"item_id": "9876543210", "column_values": {"priority": "High"}}]}}
{"name": "bulk_update_items", "arguments": {"board_id": "1234567890", "dry_run": false,
  "updates": [{"item_id": "9876543210", "column_values": {"priority": "High"}}]}}
```

Provision a DevOps board with seed items:

```json
{"name": "provision_board_from_template", "arguments": {"template": "devops",
  "workspace_id": "555000111", "board_kind": "private",
  "seed_items": [{"group": "In Progress", "name": "CI pipeline", "values": {"status": "Working on it", "priority": "High"}}]}}
```

Regenerate the catalog above after adding a tool:

```bash
make docs-tools
```
