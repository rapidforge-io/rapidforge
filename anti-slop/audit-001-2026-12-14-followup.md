# Anti-Slop Audit 001 — Follow-up, 2026-12-14

Approved fixes: findings 1-4. Finding 5 remains open (not approved).

## Fixed

1. **[FIXED, R-02]** `views/mcp_settings.html:29,31`: em dashes replaced with colons. Text now reads `Enabled: ...` / `Disabled: ...`.
2. **[FIXED, R-02]** Removed all em dashes from the affected docs files: `~/rf-site/src/docs/mcp.md` (14), `scripts.md` (5), `lua.md` (3), `kv-storage.md` (1). Replaced with colons, periods, or split sentences. Verified with `grep -n "—"` returning nothing in those files.
3. **[FIXED, R-25]** `views/mcp_settings.html:29,31`: dropped `class="has-text-grey"` on the new status lines so they inherit the normal body text color instead of `#787878` (4.42:1 on white). Pre-existing `has-text-grey` usages elsewhere (including line 5 of the same view) were left untouched as out of scope.
4. **[FIXED, R-39]** `views/mcp_settings.html:38`: added `aria-hidden="true"` to the decorative `wa-icon` inside the enable/disable button.

## Open

5. **[OPEN, R-35]** New MCP settings UI still has no recorded browser click-through (keyboard, focus, mobile breakpoints, dark theme, console errors).

## Verification

- `~/rf-site`: `npm run build` succeeded, 34 files written.
- `rapidforge`: `go build ./...` succeeded; `go test . ./mcp/ -count=1` passed.
- Local server (demo mode): `GET /settings/mcp` rendered the new text (`Disabled: ...`), `aria-hidden="true"`, and `Enable MCP`.
- Not done (part of open finding 5): browser keyboard/mobile/theme click-through.
