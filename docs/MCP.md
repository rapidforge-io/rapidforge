# RapidForge MCP

RapidForge exposes a hosted MCP endpoint so AI tools can connect to a deployed
RapidForge instance and create working pages, endpoints, and cronjobs.

## Endpoint

```text
https://your-rapidforge-instance.com/mcp
```

The endpoint requires a dedicated MCP bearer token:

```text
Authorization: Bearer rf_mcp_...
```

Browser login cookies are used to manage MCP tokens in the admin UI, but MCP
clients authenticate with bearer tokens because they run outside the browser.

## Admin Setup

1. Log in as an admin.
2. Open `Settings -> MCP`.
3. Enable the MCP server with the Enable MCP button. While it is disabled,
   `/mcp` answers `503` with `{"error":"MCP server is disabled"}`.
4. Create a token.
5. Copy the token immediately. RapidForge only shows it once.
6. Configure your AI tool with the `/mcp` URL and bearer token.

RapidForge stores only a hash of the token. Existing tokens can be revoked from
the same screen. Only `/mcp` requests with a token created by a current admin
are accepted; demoting or deleting that admin invalidates their tokens.

## Tools

The first MCP tools are:

- `rapidforge_list_blocks`
- `rapidforge_create_block`
- `rapidforge_create_page`
- `rapidforge_create_endpoint`
- `rapidforge_create_cronjob`
- `rapidforge_list_pages` / `rapidforge_get_page`
- `rapidforge_list_endpoints` / `rapidforge_get_endpoint`
- `rapidforge_list_cronjobs` / `rapidforge_get_cronjob`

The `list_*` tools read everything in one block, including scripts, settings,
auth config, canvas state, and on-fail scripts. `get_page` and `get_endpoint`
read a single item by its public path, `get_cronjob` by id.

Token scopes: `pages:read`, `webhooks:read`, `cronjobs:read` gate the read
tools. A write scope on the same entity also allows reading, so tokens created
before the read scopes existed keep working.

`rapidforge_create_endpoint` and `rapidforge_create_cronjob` accept a `code`
field. This is the business logic script that RapidForge saves and executes.
Supported `programType` values are:

- `bash`
- `lua`
- `mruby`

For endpoints, the incoming request body is available as `PAYLOAD_DATA`.
Whatever the script writes to stdout becomes the HTTP response body.

Example Lua response:

```lua
local json = require("json")
print(json.encode({ ok = true }))
```

With `Content-Type=application/json` in `responseHeaders`, this returns a JSON
response body to the HTTP caller.

## Request Authentication

`rapidforge_create_endpoint` accepts an `authConfig` object:

```json
{
  "enabled": true,
  "tokens": ["test2"]
}
```

When `enabled` is true, callers must send `Authorization: Bearer <one of tokens>`
or the endpoint answers `401`. Enabling auth without at least one non-empty
token is rejected, because it would leave the endpoint reachable.

## On-Fail Scripts

Endpoints and cronjobs accept `onFailScript`, `onFailScriptType` (`bash`,
`lua`, or `mruby`), and `onFailEnabled`. The script runs when the main script
exits non-zero, and receives `FAILURE_EXIT_CODE`, `FAILURE_OUTPUT`, and
`FAILURE_ERROR`.

## Example Client Configuration

```json
{
  "mcpServers": {
    "rapidforge": {
      "url": "https://your-rapidforge-instance.com/mcp",
      "headers": {
        "Authorization": "Bearer rf_mcp_your_token_here"
      }
    }
  }
}
```
