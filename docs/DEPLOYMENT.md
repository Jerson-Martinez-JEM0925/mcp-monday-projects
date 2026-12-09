# Deployment

## Choose a transport

| Transport | When | Auth |
|---|---|---|
| stdio (default) | One person, MCP client starts the container | Token from the environment or an OAuth token file |
| Streamable HTTP | Shared or remote use behind a reverse proxy | Bearer token per request, plus `MCP_CLIENT_KEY` |

## Pin the image

Releases publish `ghcr.io/jersonmartinez/mcp-monday-projects` as `X.Y.Z`
(immutable), `X.Y` and `latest`. Pin the exact version, or its digest, in
anything that matters:

```bash
docker pull ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
docker inspect --format '{{index .RepoDigests 0}}' ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
```

Then reference `image: ghcr.io/jersonmartinez/mcp-monday-projects@sha256:<digest>`.

## MCP client entry (stdio)

```json
{
  "mcpServers": {
    "monday": {
      "command": "docker",
      "args": [
        "run", "--rm", "-i",
        "--env-file", "/absolute/path/to/.env",
        "ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z"
      ]
    }
  }
}
```

Keep the token in the referenced `.env`, not in the client configuration file.

## Hardened container flags

The process is non-root on a distroless image. These flags add defense in
depth; they have not changed the server's behavior in the documented setups:

```bash
docker run --rm -i \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --env-file /absolute/path/to/.env \
  ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
```

For Compose, the equivalent keys are `read_only: true`, `cap_drop: [ALL]` and
`security_opt: ["no-new-privileges:true"]`.

### OAuth token file and refresh

The shipped `compose.yaml` mounts `${HOME}/.config/mcp-monday` at `/oauth`
read-only. Monday rotates refresh tokens, so the startup refresh needs a
writable directory; when it is read-only the refresh is skipped and an expired
token must be renewed with `make oauth-refresh` or a new login. If you want
automatic refresh, mount a dedicated directory read-write that holds only the
token file, with owner-only permissions.

## Streamable HTTP

```bash
MCP_TRANSPORT=streamable-http
MCP_HTTP_HOST=0.0.0.0          # only inside a container, behind a proxy
MCP_AUTH_MODE=request
MCP_CLIENT_KEY=<generated secret>
MCP_HTTP_REQUIRE_TLS=true
```

Endpoints are `/healthz`, `/readyz` and `/mcp`. Do not expose the port
directly. Use `MCP_ALLOWED_TOKEN_PREFIXES`, the rate limit and the body limit
as documented in the README configuration table.

## Release and rollback

Upgrade by changing the pinned version. To roll back, pin the previous
`X.Y.Z`; released tags are immutable. See [RELEASING.md](RELEASING.md).
