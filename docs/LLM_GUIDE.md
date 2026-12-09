# Guide for LLM clients

Short, factual orientation for models and agent builders.

## What this server is

An MCP server for monday.com with typed tools. The monday workspace is the
source of truth: call tools for live data instead of answering from memory.

## Start every session with

1. `server_info` for version and effective policy.
2. `list_tool_catalog` or `search_tools` for what is available. Tools above the configured access level are absent by design.
3. `get_board_schema` before any write to a board.

## Conventions

- IDs are strings or integers returned by tools. Never invent them.
- List tools paginate. Follow the cursor and say when a result is partial.
- Column values may be friendly (`"Done"`, `"2026-10-01"`, `[user_id]`); they are validated against the live schema. See [COLUMN_VALUES.md](COLUMN_VALUES.md).
- Bulk tools are `dry_run: true` by default. Show the plan, get approval, then apply.
- A blocked call returns an actionable error. Report it; do not route around it.

## Tool groups

See the table in the [README](../README.md#tool-catalog) and the generated
[TOOLS.md](TOOLS.md). Machine-readable summary: [`llms.txt`](../site/llms.txt).

## Approval rules

Follow [WORKFLOWS.md](WORKFLOWS.md#approval-boundaries). Writes, bulk applies,
archives and deletes need a person's go-ahead for the specific target.
