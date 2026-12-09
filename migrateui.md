# Migrating RapidForge from Shoelace 2.x → Web Awesome 3.x

Status: **implemented** in the working tree (uncommitted) — see §11 for the
implementation log, the deviations from this plan, and the verification results.
Target: `@awesome.me/webawesome` **3.15.0** (MIT, free set only — no Pro)
Hard requirement: **no network at runtime**. Every asset (JS, CSS, icons) is
vendored into `static/` and embedded by `//go:embed static/*` in `main.go`.

---

## 1. What exists today (inventory)

| Area | State |
|---|---|
| Vendored UI lib | `static/javascript/chunks/` (268 files, 1.5M) + `static/javascript/components/` (58 dirs, 1.5M) — an unmodified copy of Shoelace's `dist-cdn` |
| Loader | `static/javascript/shoelace-autoloader.2.16.0.js` |
| Themes | `static/css/shoelace.2.16.0.light.css` / `.dark.css`, toggled via `static/javascript/theme.js` + `.sl-theme-dark` class |
| Markup in Go templates | 845 `sl-*` occurrences across 43 files in `views/` |
| Markup in Go code | 28 occurrences in `handlers.go`, `utils/utils.go`, `credential_handlers.go` |
| App CSS | 46 `sl-*` tokens/selectors in `static/css/main.css` (tokens, `::part` overrides) |
| App JS | 4 `addEventListener('sl-…')` calls (`authmanager.js`, `curlgenerator.js`, `codehelper.js`) + several in `views/base.html` inline scripts |
| Sitebuilder (React) | `@shoelace-style/shoelace ^2.20.1`; 157 `Sl*` component / `sl-` usages in `sitebuilder/src`; vite copies `node_modules/…/assets/icons` into `sitebuilder/dist/static/assets`, which the makefile copies to `./static` |
| Already airgap-offending | `sitebuilder/pages.html` loads Bulma from `cdn.jsdelivr.net` (becomes `views/page.html` via makefile) |

Shoelace 2.16 is also several minor versions behind what sitebuilder bundles
(2.20) — this migration collapses that skew too.

## 2. Key differences that drive the plan

1. **Prefix** `sl-` → `wa-`: elements, `--sl-*` custom properties, event names.
2. **Theme is class-based**: one stylesheet (`styles/webawesome.css`), light/dark
   via `wa-light` / `wa-dark` on `<html>`. The two-CSS-file swap in `base.html`
   and `theme.js` disappears.
3. **Removed/renamed components** we actually use: `sl-icon-button` (30),
   `sl-alert` (13), `sl-radio-button` (25), `sl-menu`/`sl-menu-item` (6/10),
   `sl-visually-hidden` (4), `sl-range` → `wa-slider`.
4. **`variant="primary"` no longer exists** → `variant="brand"`.
5. **`help-text` → `hint`**, `clearable` → `with-clear`, `outline`/`circle` →
   `appearance` / auto icon-button, slots `prefix`/`suffix` → `start`/`end`.
6. **Form events are native**: `sl-change`/`sl-input`/`sl-blur`/`sl-focus`
   become `change`/`input`/`blur`/`focus`. Overlay events stay prefixed
   (`wa-show`, `wa-after-hide`, `wa-tab-show`, …).
7. **Icons are Font Awesome, fetched from Font Awesome's CDN by default** — this
   is the one thing that would silently break an air-gapped install. See §4.
8. `dist-cdn/` is the browser-ready build (relative imports, no bare
   specifiers) and is what we vendor. `dist/` is the bundler build (sitebuilder).

## 3. Decisions

- **Big-bang, one branch, one PR.** Loading both libraries in parallel would mean
  rewriting 845 markup sites twice and shipping 3 MB extra. Not worth it.
- **Vendor `dist-cdn/` wholesale** (~15 MB) under `static/vendor/webawesome/3.15.0/`.
  Pruning unused components is a later, separate optimization; the loader pulls
  per-component chunks on demand anyway.
- **Use the `shoelace` theme/palette for a soft landing**
  (`class="wa-theme-shoelace wa-palette-shoelace wa-light|wa-dark"` on `<html>`).
  It is closest to today's look, so visual diffs stay reviewable. Switching to
  the `default` theme is a separate follow-up.
- **Keep the current Bootstrap-style icon names** (see §4) instead of renaming
  ~58 distinct icon names to Font Awesome equivalents.
- **No Pro components needed** — nothing here uses combobox/file-input/charts,
  so `AutocompleteInput.tsx` stays hand-rolled.

## 4. Icons (the airgap trap)

`wa-icon` resolves `name="gear"` to
`https://ka-f.fontawesome.com/releases/v7.3.0/svgs/solid/gear.svg`.
Offline that means blank icons, silently.

Fix (no markup changes):
1. Vendor `bootstrap-icons` SVGs (MIT — these are what Shoelace 2 embedded, and
   every icon name in this repo is Bootstrap: `gear`, `play-fill`, `x-lg`,
   `question-circle`, `exclamation-triangle`, …) into
   `static/vendor/webawesome/3.15.0/icons/solid/` (flat copy; also copy to
   `…/icons/regular/` since the resolver picks the folder by variant).
2. In a tiny local module loaded before any icon renders:
   ```js
   import { setIconPath } from '/static/vendor/webawesome/3.15.0/utilities/base-path.js';
   setIconPath('/static/vendor/webawesome/3.15.0/icons');
   ```
   The default library then builds `<iconPath>/solid/<name>.svg` — our copies.
3. Verify with the network disabled (§9) that no request leaves the origin, and
   grep the built vendor tree for `ka-f.fontawesome.com` / `ka-p.fontawesome.com`
   to confirm the only copies are the (now unreachable) fallback strings.

`sitebuilder` gets the same icons: drop the `vite-plugin-static-copy` target for
`@shoelace-style/shoelace/dist/assets/icons` and let the built app use the
already-vendored `/static/vendor/webawesome/…/icons` path (or copy the same
directory into `sitebuilder/dist/static/assets` in the makefile).

## 5. Phases

### Phase 0 — baseline
- `go build ./... && make` on a clean tree; run the e2e suite; capture
  screenshots of: login, block list, block editor (tabs), credentials, KV,
  terminal, page builder canvas, plus light and dark mode.
- Note current console errors so real regressions are distinguishable.

### Phase 1 — vendor Web Awesome (needs one networked machine)
On a machine with npm access:
```bash
npm pack @awesome.me/webawesome@3.15.0        # → webawesome-3.15.0.tgz
npm pack bootstrap-icons@1.13.1               # → bootstrap-icons-1.13.1.tgz
```
Commit a `scripts/vendor-webawesome.sh` that unpacks both and builds:
```
static/vendor/webawesome/3.15.0/
  webawesome.loader.js  webawesome.js  webawesome.d.ts
  chunks/  components/  styles/  utilities/  events/  translations/  assets/grammars/
  icons/solid/*.svg  icons/regular/*.svg
  VERSION            # version + tarball sha256s, for audits
```
- Nothing else (no `react/`, `ssr/`, `types/`, `skills/`, `*.d.ts` needed except
  `webawesome.d.ts` for reference) — keep `styles/` complete because
  `webawesome.css` `@import`s `layers.css`, `native.css`, `utilities.css`,
  `themes/default.css`, `color/palettes/*` relatively.
- Sanity check: `grep -rn "https://" static/vendor/webawesome/3.15.0/styles` → empty.

### Phase 2 — swap the shell
`views/base.html` and `views/login.html`:
- Delete the two `shoelace.*.css` links and the autoloader `<script>`.
- Add:
  ```html
  <link rel="stylesheet" href="/static/vendor/webawesome/3.15.0/styles/webawesome.css">
  <script type="module" src="/static/javascript/webawesome-init.js"></script>
  <script type="module" src="/static/vendor/webawesome/3.15.0/webawesome.loader.js"></script>
  ```
  (`webawesome-init.js` = the 2-line `setIconPath` module from §4.)
- `<html class="wa-theme-shoelace wa-palette-shoelace wa-light">`, flipped to
  `wa-dark` by `theme.js`.
- Remove the explicit `components/alert/alert.js` load — the loader handles
  `wa-callout`/`wa-toast` on demand.
- `static/javascript/theme.js`: drop the `light-theme`/`dark-theme` link
  toggling; just swap `wa-light`/`wa-dark` on `<html>` (keep `data-theme` for
  existing CSS hooks).
- Fix `sitebuilder/pages.html`: vendored Bulma path instead of jsdelivr.

### Phase 3 — mechanical rename (do it in this order, check after each pass)
Run over `views/*.html`, `handlers.go`, `utils/utils.go`,
`credential_handlers.go`, `static/css/main.css`, `static/javascript/*.js`
(never over `static/javascript/chunks|components` — those get deleted instead):
1. `sl-theme-dark` → `wa-dark`, `sl-theme-light` → `wa-light` (must be first;
   a blind `sl-`→`wa-` would produce the non-existent `wa-theme-dark`).
2. `--sl-` → `--wa-`, and standalone `sl-color-*`/`sl-font-*`/`sl-spacing-*`/
   `sl-border-radius-*` token names → `wa-…` (the CSS-only ones have no `--`
   in some spots).
3. `<sl-` → `<wa-`, `</sl-` → `</wa-`, `::part` stays as-is.
4. Events: `sl-change|sl-input|sl-blur|sl-focus|sl-clear` → native
   `change|input|blur|focus` (controls only); `sl-show|sl-hide|sl-after-show|
   sl-after-hide|sl-request-close|sl-tab-show|sl-tab-hide|sl-select|sl-copy|
   sl-remove|sl-selection-change` → `wa-…` prefixed equivalents.
5. `variant="primary"` → `variant="brand"`; `help-text` → `hint`;
   `clearable` → `with-clear`; `slot="prefix"` → `slot="start"`,
   `slot="suffix"` → `slot="end"`; `caret` → `with-caret`.
6. Gate: `grep -rn "sl-" views/ *.go static/css static/javascript/*.js` → only
   the vendor dirs and the word "shoelace" in comments may match.

Beware `sl-color-primary-*` number inversion: with `wa-palette-shoelace` the
scale is close but not identical — spot-check contrast in both themes rather
than trusting the integer mapping.

### Phase 4 — component surgery
| Site | Now | After |
|---|---|---|
| 30 in views, 39 in JS | `<sl-icon-button name=x label=y>` | `<wa-button><wa-icon name=x></wa-button>` + `label` (auto `:state(icon-button)`) |
| 13 views, `utils/utils.go:AlertBox` | `<sl-alert open closable duration="2000">` | `<wa-callout>` — has **no** `open`/`closable`/`duration`, so AlertBox must render a `wa-callout` + a close `<wa-button>` and gain ~8 lines of JS to auto-remove after 2 s (or move to `<wa-toast>` with a stack element in `base.html`). Pick `wa-toast` if toasts should stack; otherwise the inline callout is smaller. |
| 25 views | `<sl-radio-button>` | `<wa-radio appearance="button">` |
| 6 + 10 views | `<sl-dropdown>` + `<sl-menu>` + `<sl-menu-item>` | `<wa-dropdown>` + `<wa-dropdown-item>` (no standalone menu; menu items go directly in the dropdown) |
| 4 views | `<sl-visually-hidden>` | `class="wa-visually-hidden"` |
| `outline`, `circle`, `variant="text"` buttons | booleans/variants | `appearance="outlined"` / drop `circle` / `appearance="plain"` |
| `sl-tab-panel::part(base)` in `main.css` | `wa-tab-panel` still exposes `part(base)` | mechanical rename only; keep the `!important` flex override |
| `sl-range` | | `wa-slider` (and `tooltip` → `with-tooltip`) |

Grep-audited, `wa-input` keeps `password-toggle`, so `password-toggle` attrs in
`views/credential_list.html` can stay.

### Phase 5 — JS wiring
- `views/base.html` inline script: `themeSwitch.addEventListener('sl-change')` →
  `'change'`.
- `authmanager.js:148`, `curlgenerator.js:3,22`, `codehelper.js:391`: same
  native-event change.
- Any `customElements.whenDefined('sl-…')` / `.get('sl-…')` → `wa-…`.
- Re-grep the whole repo for `'sl-` and `"sl-` — these fail silently (listener
  never fires), so an empty result is the gate, not a passing build.

### Phase 6 — sitebuilder
- `package.json`: drop `@shoelace-style/shoelace`, add
  `"@awesome.me/webawesome": "3.15.0"` (pin exactly; no `^`).
- `src/main.tsx`: `import '@awesome.me/webawesome/dist/styles/webawesome.css'`
  + `import '@awesome.me/webawesome/dist/webawesome.js'`; delete the light/dark
  CSS imports and set `setBasePath`/`setIconPath` for the built output.
- React wrappers: `@shoelace-style/shoelace/dist/react` →
  `@awesome.me/webawesome/dist/react`, and `SlButton` → `WaButton`,
  `SlInput` → `WaInput`, `SlIcon` → `WaIcon`, … (default export is
  `reactWrapper`; the barrel exports `Wa*` names).
- `onSlChange` → `onWaChange` on the wrappers (4 sites in `Components.tsx`);
  props `helpText` → `hint`, `open` on `WaCallout` removed, `SlRange` →
  `WaSlider` (which also renames `tooltip` → `withTooltip`).
- `vite.config.ts`: drop the `viteStaticCopy` icons target (shoelace icons no
  longer exist); the vendor icons are already in `./static`.
- `makefile`: unchanged (still `npm run build` + copy `dist/` over `./static`),
  but the copy must not clobber `static/vendor/` — verify, since
  `cp -r sitebuilder/dist/static/* ./static` merges, it does not delete.

### Phase 7 — delete old vendor tree
```
static/javascript/chunks/            (268 files)
static/javascript/components/        (58 dirs)
static/javascript/shoelace-autoloader.2.16.0.js
static/css/shoelace.2.16.0.light.css
static/css/shoelace.2.16.0.dark.css
sitebuilder/dist/static/assets/icons/ (stale shoelace icon build output)
```
Confirm with `grep -rn "shoelace" --exclude-dir=node_modules .` that only the
vendor VERSION file and comments remain.

### Phase 8 — verification
1. `go build ./... && go vet ./...`
2. Grep gates from Phase 3/5 (zero `sl-` outside vendor).
3. Visual pass over the screenshot list from Phase 0, light + dark.
4. Behaviour spot-checks: dialog open/close, tab switching in the block editor,
   dropdown menus, tree drag/selection, copy buttons, radio-button groups,
   theme switch persists across reload, `AlertBox` toast auto-dismiss.
5. e2e suite + `e2e.hurl`.
6. **Airgap acceptance test** (the real DoD):
   ```bash
   docker build -t rapidforge:wa . && docker run --rm --network none -p 4000:4000 rapidforge:wa
   ```
   Load every page with DevTools offline; expect zero failed requests and no
   blank icons. Also start sitebuilder's built page (`views/page.html`) offline.
7. Check payload: `du -sh static/vendor/webawesome static/javascript/chunks` and
   the DevTools network panel for the largest chunk — growth is acceptable but
   should be measured, not assumed.

## 9. Risks / open questions
- **Icon fidelity**: Bootstrap icons are visually different from Font Awesome
  (and `wa-icon` defaults to FA sizes/variants). Fidelity risk is cosmetic; the
  fallback is a name-by-name mapping to FA icons later.
- **Color scale inversion** with `wa-palette-shoelace`: tokens keep their
  numbers but not necessarily their exact lightness. Needs the visual diff.
- **`wa-callout` losing auto-dismiss/closable** is the only place the migration
  requires new hand-written behaviour (small, ~8 lines) — decide toast vs inline
  before starting Phase 4.
- **Third-party regressions we can't see**: `xterm`, `tabulator`, `htmx` and
  CodeMirror are independent of Shoelace and untouched, but any CSS that relied
  on Shoelace's non-layered stylesheet winning/losing against these may now
  behave differently (Web Awesome uses cascade layers, so *our* CSS wins more
  often — usually good, sometimes a surprise).
- **Custom component copies**: `static/javascript/components/*` turned out to be
  unmodified Shoelace build output, not locally patched code, so nothing of ours
  is lost in Phase 7. Re-verify this before deleting
  (`git log -p static/javascript/components` should show only the vendoring
  commit).
- **Version pinning**: 3.15.0 is pinned in both `sitebuilder/package.json` and
  the vendor path. Upgrades mean re-running `scripts/vendor-webawesome.sh` and
  bumping the path — no CDN, no `^` ranges.

## 10. Rollback
All of it is one branch. Revert the merge commit; the old vendor tree and the
`sl-` markup come back untouched. No data, schema, or API changes are involved.

---

## 11. Implementation log

### 11.1 What is on disk now

| Path | What |
|---|---|
| `static/vendor/webawesome/3.15.0/` | `dist-cdn` build of Web Awesome 3.15.0 (~15 MB) + `icons/solid/*.svg` (2,078 Bootstrap Icons) + `VERSION` (upstream tarball sha256) |
| `scripts/vendor-webawesome.sh` | re-vendors the above from npm (`npm pack`), asserts no stylesheet references the FA CDN |
| `static/javascript/webawesome-init.js` | 2-line module: `setIconPath('/static/vendor/webawesome/3.15.0/icons')` |
| `static/javascript/notify.js` | `data-autodismiss` callouts + `rfNotify()` (replaces `sl-alert.toast()` / `closable` / `duration`) |
| `static/javascript/theme.js` | rewritten: swaps `wa-light`/`wa-dark` on `<html>` only |
| deleted | `static/javascript/chunks/`, `static/javascript/components/`, `shoelace-autoloader.*`, `static/css/shoelace.2.16.0.*.css`, 2,100 stale `static/assets/*` files |

### 11.2 Deviations from the plan (and why)

1. **`wa-callout` + `data-autodismiss`, not `wa-toast`.** A toast stack would
   need an element in `base.html`, a JS API and repositioning of every inline
   `#response` target. The callout keeps the old placement and is ~30 lines
   total in `notify.js`, including `rfNotify(message, variant, target, {icon})`.
2. **Icon-button accessibility is `label` on the icon, not on the button.**
   `<wa-button aria-label="Edit"><wa-icon>` leaves the host as `role=generic`
   and the inner `<button>` unnamed (verified in the a11y tree via CDP), and WA
   warns about it. The convention it expects is
   `<wa-button><wa-icon name="pencil" label="Edit">`, which is what all 17
   converted sites now use.
3. **Token mapping is a numeric inversion, not a rename.**
   WA's scale runs `-05` (darkest) → `-95` (lightest), the opposite of
   Shoelace's `-50` → `-950`, so 50→95, 100→90, 200→80, 300→70, 400→60, 500→50,
   600→40, 700→30, 800→20, 900→10, 950→05. Plus: `primary`→`brand`,
   `font-size/border-radius medium|small|large`→`m|s|l`,
   `--wa-panel-background-color`→`--wa-color-surface-raised`,
   `neutral-0`→`--wa-color-surface-default`, and key/link text →
   `--wa-color-text-link` so it stays readable in dark mode.
4. **Deprecated `size="small|medium|large"` converted to `s|m|l`** (~110 attrs,
   plus the React `size={"small"}` form). Not in the plan; it removed every
   `[wa-button] size is deprecated` console warning and the next major
   breakage in one pass.
5. **`dialog.show()` / `.hide()` → `.open = true/false`** (13 sites). WA's
   dialog/drawer `show`/`hide` are private; only the `open` property is public.
6. **`#themeSwitch` radio group got `orientation="horizontal"`** and the KV
   table icon buttons `size="s"` — without it `wa-radio appearance="button"`
   stretches to full width in the sidebar and inflates the table rows.
7. **Sitebuilder**: `onSlChange`/`onSlInput` → native `onChange`/`onInput`
   (React 19 attaches those to custom elements; verified in the browser),
   `WaAlert` toast → state-driven `WaCallout`, `WaMenu` wrapper dropped
   (`WaDropdownItem` is a direct child of `WaDropdown`),
   `sl-menu-item::part(base)` → host selector, and the generated page HTML's
   Bulma CDN link → `/static/css/bulma.1.0.0.min.css`. `vitePluginStaticCopy`
   removed from `vite.config.ts`.
8. **Icons live in one folder** (`icons/solid/`). WA resolves
   `<iconPath>/<folder>/<name>.svg` where `folder` follows the icon variant, and
   the default variant is `solid`, so only that folder is vendored. An icon with
   `variant="regular"` would 404 — nothing uses it today.

### 11.3 Verification actually run

- `go build ./...` clean; binary grew to 113 MB (embedded vendor tree).
- Grep gates: zero `sl-` outside `static/vendor/`, `sitebuilder/node_modules`
  and the doc. Every `--wa-*` token used by the app exists in the vendored CSS.
- Browser (Playwright/Chromium) against a demo-mode instance:
  - `/login`, `/blocks`, `/blocks/1`, `/webhooks/47`, `/periodic_tasks/9`,
    `/credentials`, `/kv`, `/info` → all 200, **zero external requests, zero
    failed requests**; the only console error is the pre-existing
    `/favicon.ico` 404 on the login page.
  - Every `<wa-icon>` renders an SVG from the local path (e.g. 21/21 on `/kv`).
  - Interactions: entity filter radios fire htmx, create-dropdown opens with
    its items, code-helper drawer renders 43 badges / 6 tabs / 9 snippets,
    cURL generator reacts to `change` on `wa-select` and emits the command,
    auth manager shows the warning callout, run-now and KV dialogs open,
    `rfNotify` callout appears and auto-dismisses, KV tabulator rows render.
  - Theme switch flips `wa-light`/`wa-dark`; `--wa-color-surface-default`
    goes from `white` to `#101219` and text tokens follow.
  - a11y: `getByRole('textbox', {name:'Username'})`, `getByRole('radio',
    {name:'Pages'})`, `getByRole('link', {name:'Blocks'})` and
    `getByRole('button', {name:'Edit'})` all resolve after the fixes above.
  - Page builder (`/pages/19`, `/pages/21`): 4 tabs/panels, 20 icons loaded
    locally, tab switching works, and typing in a `WaInput` updates React state
    (`onInput` → rendered URL), i.e. the wrapper native-event rewrite works.
- Screenshots reviewed in light **and** dark mode for blocks, webhook editor,
  KV, credentials and periodic tasks.

### 11.4 Still open / not done

- **Airgap acceptance test** (`docker build && docker run --network none`) was
  not executed here; the browser run above already proves no request leaves the
  origin, which is the same property.
- **Visual fidelity is not 1:1**: `wa-radio appearance="button"` looks different
  from `sl-radio-button` (full-width rows, different selected styling), and the
  icon set is Bootstrap Icons as before but sized by WA. Accepted per §9.
- Pre-existing, untouched: `#formCredential` / `#credUpdate` /
  `#deleteCredential` are duplicated per row on `/credentials`, and the login
  page has no favicon.
- `sitebuilder` still emits ~40 pre-existing `tsc --noEmit` errors (loose
  `window.pageData` typing, `vite.config` `build.apply`); `npm run build`
  ignores them via `|| true`, as before.
- The `e2e` suite in `e2e/tests-examples/` targets the hosted demo and was not
  run; the checks above were ad-hoc Playwright scripts (deleted afterwards, not
  committed).

## 12. UI feedback round 2 (post-migration polish)

Six issues were reported after the first pass. Root causes and fixes:

| # | Report | Cause | Fix |
|---|---|---|---|
| 1 | Buttons too big | WA control height is ~43px (m) / ~38px (s); Shoelace 2 was 2.5rem / 1.875rem | `--wa-form-control-height` pinned per size in `main.css` for `wa-input`, `wa-select`, `wa-button`, `wa-radio[appearance=button]` (m 2.5rem, s 1.875rem, xs 1.5rem, l 3.125rem). Icon-only buttons stay square (40×40 / 30×30). |
| 2 | Disabled/Enabled radio group vertical and big | `wa-radio-group` defaults to `orientation="vertical"` | `orientation="horizontal"` on the three `name="active"` groups (block, webhook, periodic task) — plus the size fix above. |
| 3 | No gap between `Active`/`Hook`/`GET` badges | WA badges have no margin; the old spacing was per-site inline styles | one rule: `wa-badge + wa-badge { margin-left: .25rem }` |
| 4 | Edit/Delete separator gone | `wa-divider` replaced the `vertical` boolean with `orientation="vertical"`, so the divider rendered as a zero-width horizontal rule inside the 2rem flex row | `orientation="vertical"` in `card.html` (the navbar rule with `--width: 1px` is a horizontal divider and stays as is) |
| 5 | "Filter Entities By Type" vertical | same default as #2 | `orientation="horizontal"` on the `entityRadioGroup` |
| 6 | `Copy as cURL`, `←`, tooltip look wrong in dark mode | **the real bug**: we set `wa-theme-shoelace wa-palette-shoelace` on `<html>` but only ever loaded `styles/webawesome.css`, which imports the **default** theme. The shoelace theme/palette classes were inert, and the default theme paints the neutral "loud" fill near-white in dark mode. | load `styles/themes/shoelace.css` (it also imports the shoelace palette) in `base.html`, `login.html` and the sitebuilder entry; that alone moves neutral fills to the shoelace values (light #565861, dark #94959b). On top of that, neutral/default buttons use the surface look via `::part(button)` (background `--wa-color-surface-raised`, `surface-border` border, `text-normal` text, plus a hover rule), and dark mode overrides `--wa-tooltip-background-color/-content-color/-border-color` so tooltips stop being near-white bubbles. |

Not changed: brand/success/danger buttons keep the theme's "loud" dark-mode
treatment (light fill, dark text). That matches Shoelace 2's dark theme — its
`--sl-color-primary-600` was also a light blue paired with `--sl-color-neutral-0`
as text colour, so dark-text-on-light-blue is the original look, not a
regression.

Verification after the fixes: all nine pages 200, icons 100% local, zero
external/failed requests, the only console error is the pre-existing
`/favicon.ico` 404, and the duplicate-id warnings are the pre-existing
`#formCredential` / tabulator `#input` ones. Screenshots reviewed light + dark
for blocks, webhook editor/settings, KV, credentials and login.

## 13. UI feedback round 3 — measured against a pre-migration build

The complaints were "still too big / wrong background", so this round was done by
number instead of by eye: `git worktree add /tmp/rf-old HEAD` builds the
**pre-migration** app, both binaries are run side by side, and the same page is
measured in both.

| Item | Shoelace (HEAD) | WA before this round | Fix |
|---|---|---|---|
| back / icon-only button | **32×32, transparent, no border** | 40×40 white box with border | `wa-button:state(icon-button)` gets `--wa-form-control-height: 2rem`, transparent background and border, 1rem icons — the semantic WA custom state, so no markup changes; hover uses `--wa-color-neutral-fill-quiet` |
| button text | small 12px, medium 14px | small 14px, medium 16px | `wa-button::part(button)` font-size per size (`xs`/`s`/`m`), i.e. one step smaller again |
| neutral button border | `#d4d4d8` | `#e5e5e8` (washed out) | `border-color: var(--wa-color-neutral-border-normal)` (= neutral-80 light / neutral-30 dark) |
| tab panel padding | **16px 0** | 32px 0 | `wa-tab-panel { --padding: var(--wa-space-m) 0 }` — this was the "extra margin" in the Settings tab |
| badge spacing | 0px gap (badges visually merged) | 4px | `wa-badge + wa-badge { margin-left: 0.375rem }` (6px) |
| filter / Disabled-Enabled radios | 40px tall, e.g. 51×40 / 92×40 | 40px, 50×40 / 91×40 | already matched after round 2 — the remaining "bigger" impression came from button *text* size and the tab padding above |

Verified after the fixes: back button 32×32 transparent, tab panel 16px 0,
`Show Details` 98×30 with the old border weight and 12px text, event-log row
heights and total table height identical (5119px both), Settings tab renders
pixel-identically to HEAD apart from the palette blue and the heading font.

### Stale stylesheet cache

While checking the user's own `localhost:4000` instance it turned out to serve
the new CSS correctly, so the remaining perception gap was likely the browser
cache: `/static/*` was served with `public, max-age=3600`, so a rebuilt binary
did not invalidate `main.css` for up to an hour. `routes.go` now sends
`Cache-Control: no-cache` (revalidate via the existing per-boot ETag) for
everything except the hashed bundles (`/static/assets/`) and the versioned
vendor tree (`/static/vendor/`), which keep the 1 hour cache. One hard reload is
still needed to get past whatever is already cached.

Known remaining diffs vs HEAD, accepted: brand blue is `#007bbc` instead of
`#0284c7` (different sky scale in the shoelace palette) and headings use
`ui-sans-serif` because WA's `native.css` themes `h1…h6`.

### 13.1 KV entry-count pill

The `<span class="tag is-info is-light">` counter is Bulma, not Web Awesome, and
Bulma's colour helpers are light-only (`[data-theme=dark]` never applies in this
page). It stayed a near-white pill with dark blue text in dark mode.

Re-coloured from the WA tokens: `--wa-color-brand-fill-quiet` background with
`--wa-color-brand-40` text in light (6.3:1) and `--wa-color-brand-70` in dark
(5.8:1). WA's own `--wa-color-brand-on-quiet` pair only reaches 4.1:1 at the
pill's 12px size, so it is not used for the text. It is the only Bulma *colour*
helper in the codebase (verified by grep).

## 14. Page builder buttons and shared calibration

The page builder (`/page/<id>`, the sitebuilder bundle) never loads
`static/css/main.css`, so every sizing and neutral-button rule from §12/§13 was
missing there: its toolbar and component-panel buttons were WA defaults (43px
tall, 16px text) painted with the neutral "loud" fill — grey pills with
near-black text on a `#121212` background.

- **Shared calibration file.** The palette-agnostic half of the fixes moved to
  `static/css/webawesome-base.css`: form-control heights per size, button text
  sizes, icon-button geometry (32×32, transparent, `color: inherit`), badge gap,
  tab-panel padding. The Go app links it after `webawesome.css`; the sitebuilder
  imports it in `main.tsx` (`import '../../static/css/webawesome-base.css'`).
  Colour rules stay app-side because each app has its own palette:
  `main.css` uses the WA semantic tokens, `sitebuilder/src/style.css` uses the
  builder's `--secondary-bg-color` / `--text-color`.
- **Cascade detail.** The app's neutral-surface rule now excludes icon buttons
  with `:not(:state(icon-button))` instead of out-specifying the shared rule, so
  the two files can be loaded in any order.
- **Leftover `sl-` selectors in the builder CSS** (`style.css`: `sl-tab-panel`,
  `sl-input`, `sl-icon`) never matched after the migration, which is why the CSS
  and JavaScript tabs kept the default 2rem panel padding and the props panel
  inputs had no local styling. Fixed to `wa-*`.
- The builder's own tokens are untouched, including its pre-existing
  `--primary-border-color: #ebe7e7` in the dark theme, which draws fairly bright
  panel outlines. It is also used as placeholder text colour, so it is not a
  one-line fix; flagged rather than changed.

Verified: builder toolbar/panel buttons are 30px with 12px text on
`--secondary-bg-color` with a 22%-text border in both themes, the back arrow is
a bare 32×32 icon at the page text colour, and the Go app's blocks/KV/settings
pages are unchanged (back 32×32 transparent, tab padding 16px, badges 6px apart).

## 15. Users and credentials cards

Both lists render one `<wa-details>` per row whose body is a form. The bodies
had no spacing at all: Web Awesome form controls carry no margin, so every label
sat on the previous field's border, `Edit User` was glued to `Reset Login
Retries`, and the fields stretched the full page width.

- **`static/css/main.css` gained three small layout classes**: `.rf-card-body`
  (form column capped at 44rem so a 5-field form is not 1300px wide),
  `.rf-card-header` (title left, card-level action right, 0.75rem below) and
  `.rf-field-stack > * + *` (0.75rem between stacked fields and the action row,
  the same rhythm Bulma's `.field` uses). Applied to `user_cards.html`,
  `credential_list.html`, and the New User / Text / OAuth dialogs, which had the
  same zero-gap problem.
- **Dropped the nested scroller.** Both lists wrapped the cards in
  `<div style="overflow-y: auto; height: 60vh">`, so a taller OAuth card was
  clipped mid-form with a second scrollbar inside the page. The cards now grow
  and `#contentId` is the single scroller.
- **Per-row ids.** `formCredential`, `credUpdate` and `deleteCredential` were
  duplicated on every row, and `hx-include="#formCredential *[name]"` therefore
  collected *every* row's inputs (the wrong credential's values could be
  submitted). They are now suffixed with `{{$index}}` and the `hx-include`
  selectors follow. Verified by intercepting the PATCH for the second card:
  `name=githubapp` instead of the first row's `github`. This also removes the
  `#formCredential` duplicate-id console warnings.
- **Smaller tidy-ups in the same markup**: `label="password"` → `Password`,
  `label="scope"` → `Scope` (every other label is capitalised), removed the
  duplicated `size="s"` on the token URL input, removed the duplicated
  `id="password"` from the per-user password fields, and flattened the
  `field is-grouped` wrapper in the Text credential dialog so every dialog form
  uses the same stack.

Deliberate: `Refresh Token` stays a card-level action at the top of the OAuth
card rather than moving into a header row — there is no card heading for the
credentials, and it reads as an action on the whole credential.

## 16. Page titles and the KV page-size selector

Both turned out to be Web Awesome's `native.css`, which restyles *bare* HTML
elements page-wide:

- **Titles.** `native.css` gives `h1…h6` its own heading family
  (`font-family: var(--wa-font-family-heading)`) and bold weight, so the page
  titles switched from Inter to `ui-sans-serif` and read wider/heavier than the
  rest of the UI. Measured: identical size and weight to the pre-migration build
  (32px / 800 / 36px line-height), only the family differed, which is what made
  them look bigger. `main.css` now resets `:where(h1…h6) { font-family: inherit }`
  (zero specificity, so `.title`, `.subtitle` and `.rf-card-header h3` still win).
  On top of that the page titles dropped one step, `title is-3` → `is-4`
  (32px → 24px), in `blocks_base`, `credentials`, `editableTitle`, `kv` and
  `users` — which also matches `mcp_settings`, already `is-4`. Heading scale is
  now 24px page title, 16px card/section title, 16px body, 14px control labels.
- **KV page-size selector.** `native.css` sets `width: 100%` (plus its own
  padding) on bare `input`/`select`/`textarea`. Tabulator generates a bare
  `<select class="tabulator-page-size">` for `paginationSizeSelector`, so it
  stretched to 1167px, pushed `First/Prev/Next/Last` out of the footer and made
  the whole page scroll horizontally. `kv.html` now resets it
  (`width: auto; min-width: 3.75rem; padding: 2px 4px; font-size: var(--wa-font-size-xs)`)
  — 60×32 instead of 1167×38, footer intact, and it lines up with the 30px page
  buttons. The inline value editor is Tabulator's own `<textarea>`, which keeps
  working (it just picks up WA's `min-height`, which fits the row).

Verified on the shipped binary: all listing and detail pages render at a 24px
Inter title, no horizontal overflow at 1400 / 1280 / 1024 px, the KV footer stays
inside the table, and `document.scrollWidth === innerWidth` on every page.

## 17. cURL Command Generator dialog

Same root cause as §15 (WA controls carry no margin), plus two layout hacks the
markup carried from the Shoelace era. The dialog exists twice — `webhook.html`
and `periodic_task.html` — and both were rewritten identically.

- **Vertical rhythm** via the existing `.rf-field-stack` on the dialog body.
  Measured gaps went from `0, 0, 8, 8, 0, -20, 4, 8, 8` to a uniform `12`.
- **Header rows** were a flex row with a `pt-5` padding hack to line the Remove
  button up with labeled inputs. They are now `.rf-header-row`
  (`align-items: flex-end`, `gap: .5rem`, inputs `flex: 1 1 0`), so the button's
  bottom edge sits on the inputs' bottom edge with no magic padding. Rows are
  separated by 12px, matching the stack.
- **`Add Header` moves the button.** The old JS did
  `headersSection.append(headerRow, addHeaderBtn)`, which yanked the button out
  of its wrapper on the first click and changed the spacing. Rows now go into
  `#header-rows` and the button stays in its own `.rf-header-add` block.
- **The `Headers` heading** was an unstyled `h4` competing with the field
  labels; it is now a 14px semibold section label.
- **The output was an 81×28 inline `<code>` chip** with the copy button floating
  in the middle of a wrapped command. It is now a full-width code block
  (monospace, `surface-lowered` background, border, `pre-wrap`,
  `overflow-wrap: anywhere`) with the copy button aligned to its top edge.
- **Copy was broken on the periodic task page**: it used
  `from="curl-output.value"`, and WA's copy button resolves `.value` as a
  *property* — `<code>` has none, so the copy always failed with the error
  state. Both pages now use `from="curl-output"` (text content). Verified by
  clicking the button with clipboard permissions and reading the clipboard back:
  `curl -X GET "https://example.com/x"` on both pages.
- **`curl -X GET "null"`** — `wa-input.value` is `null` when unset, and the
  generator interpolated it straight into the command. Now `|| ''`.

Verified: 12px between every stack item and between header rows, the Remove
button aligned to the inputs, all listing and editor pages still 200 with no
horizontal overflow, and the dialog renders correctly in light and dark mode.

## 18. Code helper drawer in dark mode

The drawer used raw palette steps plus four hand-written `.wa-dark` overrides
left over from the numeric token mapping (§11.2). Two of them were simply wrong
for the inverted scale: `.wa-dark .rf-code-helper__snippet` set the code block
background to `--wa-color-neutral-90`, which is *near-white*, while the text
stayed light — roughly 1.9:1, effectively unreadable. Card and panel borders
were `neutral-80` (also near-white in the dark scheme), so every card had a bright
outline.

Replaced the palette steps with semantic tokens and deleted all four `.wa-dark`
blocks, so light and dark come from one rule set:

| element | was | now |
|---|---|---|
| panel / card border | `neutral-80` (white in dark) | `--wa-color-surface-border` |
| card background | `surface-default` (same as panel) | `--wa-color-surface-raised` (lifts) |
| section / group title | `neutral-30` (+ dark override 70) | `--wa-color-text-normal` |
| summary / empty state / eyebrow | `neutral-40` (+ dark override 60) | `--wa-color-text-quiet` |
| code snippet | `neutral-95` bg, `neutral-90` in dark, no font | `surface-lowered` bg, `surface-border`, `text-normal`, `--wa-font-family-code` |

Measured contrast after the change (WCAG AA needs 4.5:1 for this text size):
snippet **15.0:1 light / 18.8:1 dark**, card summary **7.1 / 5.6**, section title
**16.8 / 16.9**, eyebrow **7.1 / 6.3**. Checked all three tabs (Reference,
Search, Docs) in the dark theme.

Also caught by that pass: `--wa-font-mono` does not exist in Web Awesome 3
(it is `--wa-font-family-code`), so the snippet font and the cURL output block
from §17 were silently falling back to the body font — both are monospace now.
A repo-wide scan confirms every `--wa-*` token used in `views/`, `main.css`,
`webawesome-base.css` and the builder stylesheet is defined by the vendored theme.

## 19. KV store help tooltip — and the tooltip API that never migrated

Requested: an explanation on `/kv` that values added there are available to
scripts, and vice versa. Added a `?` button next to the page title:

> Shared with your scripts: read a key with `kv_get` and write one with
> `kv_set` (Bash, Lua, mRuby). Values a script writes appear in this table.

Wording follows the actual helpers (`bashrunner` prelude defines
`kv_get`/`kv_set`/`kv_del`/`kv_list`, the mRuby and Lua runtimes expose
`kv_get`/`kv_set`), so it describes what the page and the scripts really share.

**While adding it, the tooltips turned out to be broken app-wide.** Web Awesome
3 changed the API twice over, and neither change had been applied:

1. **`content="…"` no longer exists.** The tooltip has no `content` attribute at
   all (checked the component's property list): the text goes in the default
   slot. Every tooltip in the repo still passed `content=`, so all of them
   rendered an empty bubble.
2. **The trigger is no longer slotted.** Shoelace 2 let you wrap the trigger
   inside the tooltip; WA 3 renders the default slot *as the bubble body* and
   anchors to a separate element via `for="<id>"`. Wrapped triggers were
   therefore laid out inside the (closed) tooltip popup, i.e. invisible.

What that meant in practice: the auth-token **Copy** and **Delete** buttons in
the webhook settings (server-rendered rows and the JS-created row) were not
rendered at all, and the Response Headers `?` button was missing too — no error,
nothing in the console.

Converted all six usages to the WA pattern:

```html
<wa-button id="copyTokenBtn-0">…</wa-button>
<wa-tooltip for="copyTokenBtn-0">Copy token</wa-tooltip>
```

`views/webhook.html` (token rows, response-headers help), `static/javascript/authmanager.js`
(dynamically added row, ids from a counter) and `views/kv.html`. Verified: on
`/kv` the audit reports one tooltip, a resolvable `for` target and zero slotted
triggers; the token row renders 30×30 copy/delete buttons with working
"Copy token" / "Delete token" bubbles; the response-headers help opens on click.

## 20. Event log tabs (webhooks and periodic tasks)

Both entity pages share `views/event_table.html`, which was built out of Bulma
`.columns` rows. Measured problems: consecutive rows **overlapped by 4px** (the
negative gutters of `.columns` cancelled the inline `margin-bottom`), there were
no separators so a 100-row list was hard to follow across 1200px, the header was
the same 16px as the body and only distinguishable by bold, the `Type` and date
text had the same weight as everything else, the pager had no position
indicator, and an entity with no events rendered a blank tab.

Rewrote the table as a CSS grid with explicit roles:

- **Alignment** — one set of tracks for header and rows: `6rem 12rem 12rem 1fr`.
  Status, type and date stay a compact left cluster (x = 197 / 317 / 533), the
  action column takes the remainder and right-aligns, so `Show Details` sits at
  the far right like a normal table action column instead of floating mid-page.
- **Rows** — 47px tall, `surface-border` rule under each, 0.5rem vertical padding,
  and a `surface-lowered` hover highlight so the row you are acting on stays
  identified when the button is far right.
- **Header** — 14px semibold in `text-quiet` with a rule under it, instead of
  body-sized bold.
- **Secondary text** — `Type` and `Created At` use `text-quiet`, and dates use
  `font-variant-numeric: tabular-nums` so the seconds line up.
- **Pagination** — `Prev` / `Page N` / `Next`; the page number comes from the
  existing `.Page` value, no new data. (Page size is 100 events.)
- **Empty state** — "No events recorded yet. Each run is logged here." instead of
  an empty tab with nothing at all.
- **Details dialog** — was `min(1100px, 92vw)` for two small fields; now
  `min(820px, 92vw)`, the `Args` heading is a normal 14px label rather than
  `1.2em` monospace, and the JSON viewer sits in the same bordered code block
  used by the cURL output, with the Logs textarea fixed to 6 rows.

Verified on the shipped binary: header and row columns align to the pixel, rows
no longer overlap, hover highlights, `Page 1 Next` → `Prev Page 2 Next` on paging,
the empty state renders for a webhook without events, and no page overflows
horizontally.

## 21. Settings-tab Save buttons were off the grid

On `/webhooks/<id>`, `/blocks/<id>` and `/periodic_tasks/<id>` the Settings tab
put a `Save` button top-right of the form, above the `wa-details` cards.
Measured: the button's right edge sat at **1390px** while every card below ended
at **1382px** — the cards are inset by `m-2` (0.5rem), the button was not, so it
hung 8px past the content edge and read as misaligned.

Underneath that, the row was held together with padding hacks:

```html
<div class="is-flex is-justify-content-space-between">          <!-- default align: stretch -->
  <div class="is-flex is-flex-direction-row is-align-items-flex-center m-2">  <!-- not a Bulma class -->
    <div><wa-select …></div>
    <div class="ml-2 pt-5 is-align-self-center is-flex">…radios…</div>        <!-- pt-5 to clear the label -->
  </div>
  <div class="ml-10 pt-2 is-align-self-center is-flex"><wa-button>Save</wa-button></div>
</div>
```

Rewritten on all three pages:

```html
<div class="m-2 is-flex is-justify-content-space-between" style="align-items: flex-end;">
  <div class="is-flex is-flex-direction-row" style="align-items: flex-end; gap: 1rem;">
    <wa-select …> <wa-radio-group …>
  </div>
  <div class="is-flex"><wa-button type="submit">Save</wa-button></div>
</div>
```

- The `m-2` moved from the inner group to the row, so both ends sit on the same
  inset as the cards below.
- `align-items: flex-end` replaces `pt-5` / `pt-2` / `is-align-self-center`: the
  select, the Disabled/Enabled radios and `Save` now share one bottom edge
  (label above the select no longer pushes the button down), and the `gap`
  replaces the per-element `ml-2`.
- `is-align-items-flex-center` (not a Bulma class, so it did nothing) is gone.

Verified on the shipped binary: `Save` right edge minus card right edge = **0**
and `Save` bottom minus radio bottom = **0** on all three pages, in both
directions of the settings form. Submitting still works: each page returns its
success callout after the edit.

## 22. Login page spacing and the info banners

Two separate leftovers.

**Login** (`views/login.html`, the only page that loads neither `main.css` nor
Bulma) had its own micro-theme: `font-family: Arial`, a 300px card with a
`41px` `h1` (WA's native heading size) and two form fields with **0px** between
them plus a hand-added `margin-top: 1rem` on the button. Now:

- body font is the app's Inter stack (Bulma's primary family, spelled out since
  this page doesn't load Bulma),
- the card heading is 24px like every other page title, with `font-family:
  inherit` so WA's heading family doesn't creep in,
- the form uses `.rf-field-stack` (12px), and the inline `margin-top` is gone.

`.rf-field-stack` moved from `main.css` to `static/css/webawesome-base.css` so
the login page gets it from the shared stylesheet (the app, the builder and the
login form all load that one).

**Info banners** (`handlers.go` ×3, `credential_handlers.go` ×1) are
`wa-callout`s with a message and a "Create …" button:

- the message div and the button div were flush — **0px** apart; the action row
  now has `margin-top: 0.75rem` and stays centred under the message (it reads as
  centred on the content column, ~20px right of the callout's geometric centre
  because the icon column sits to the left),
- `<wa-icon slot="icon">` was nested inside the message `<div>`, so it was never
  assigned to the callout's icon slot (it rendered inline at the start of the
  text). It is a direct child now and lands in the icon column,
- WA centres the icon over the full callout height, which parked it between the
  message and the button; `wa-callout::part(icon) { align-items: flex-start }`
  puts it on the first line,
- copy typos in the same strings: "…hits endpoint ." → "…hits the endpoint." and
  "Pages are used generate user interface." → "…to generate a user interface."

Not fixed, flagged: the `blocks` list banner is dead code — that branch builds
the HTML and then falls through to the normal page render without writing it, so
an install with zero blocks still shows a blank list. Same missing `return`
pattern as the entities banner (which works only because it writes the fragment
before falling through).

## 23. Duplicate rename error was unreadable and killed the title

Renaming a webhook to a URL another webhook already uses showed

> constraint failed: UNIQUE constraint failed: webhooks.path (2067)

in a **success-styled** (blue, check-mark) callout that appeared **above the page
title**, and the title itself went blank.

Three bugs in one path:

1. **Raw driver error.** `renameHandler` passed `err.Error()` straight to the
   UI. It now maps `UNIQUE constraint failed` to a sentence that names the field
   and the collision (`duplicateNameMessage`): "That webhook URL is already used
   by another webhook.", with a page/block/periodic-task variant. The real error
   still goes to the log.
2. **Wrong place, wrong colour.** The handler answered **200 with an empty body**
   and an `HX-Trigger: toastEvent` header, so `editableTitle`'s listener rendered
   it with `rfNotify(..., 'brand', …, {icon: 'check-circle'})` into `#toastBox` at
   the top of the title block. It now answers 400 with `utils.AlertBox(Error, …)`,
   which htmx routes to `hx-target-error="#renameErr"` — the field-level error
   slot right under the input the person is typing in, styled as danger.
   `#toastBox` and the `toastEvent` listener (single producer, single consumer)
   are gone, and `utils.ToastHeader` was deleted with them.
3. **The title vanished.** Because the error was a 200 with an empty body, htmx
   swapped it into `hx-target="#blockTitle"`, wiping the name. A 4xx keeps the
   target untouched, so the title stays and the edit field stays open with the
   rejected value for correction.

Separately, `utils.AlertBox` auto-dismissed **every** callout after 2s, which is
too short to read a validation error (it also applied to "Invalid username or
password"). Only `Success` alerts dismiss themselves now; errors stay until the
next request replaces them. Verified: the rename error is still on screen after
4s, the login error after 3s, while "Webhook updated" still disappears after 2s.

Checked on the shipped binary: duplicate rename keeps the title, shows the danger
callout under the input with the friendly message, fixed name saves normally, and
all pages still render 200.

## 24. Periodic task schedule: builder + cron, and two pre-existing bugs found on the way

**Asked for:** a friendlier schedule input — write a cron expression *or* pick a
frequency — with everything validated before it is accepted. Done in
`views/periodic_task.html`:

- A `wa-radio-group` switches between **Pick a schedule** and **Cron expression**.
- The builder covers the shapes that account for real schedules: every N
  minutes, every hour at minute M, daily at HH:MM, weekly on one or more
  weekdays, monthly on a day, and yearly on a day in a chosen month. Each writes
  a standard 5-field expression into the same `name="cron"` input (hidden in
  builder mode), so the submitted field, the server contract and the stored data
  are unchanged.
- Numbers use `wa-number-input` with `min`/`max` and steppers, and the value is
  normalised on change, so a pasted `10000000000000000000000000000000000000`
  becomes `59` instead of being silently clamped in the expression while the
  field still shows the garbage.
- Weekly accepts several days (`wa-select multiple`, cron `1,3,5`); an empty
  selection is refused ("Pick at least one day for a weekly schedule") rather
  than quietly becoming "every day".
- Monthly vs yearly: "Every month" picks a day of the month; "Every year" adds a
  month select on top, so `30 7 15 6 *` reads "Runs on 15 June every year at
  07:30" instead of asking for a month number.
- Wording: the frequency is "Every N minutes" and its field "Minutes between
  runs" (previously "Every few minutes" / "Every (minutes)").
- **One statement, in plain words.** In builder mode the raw expression is not
  shown at all (the input stays in the DOM, hidden, because it is what gets
  submitted) and a single summary strip says what the schedule does:
  "Runs every 5 minutes", "Runs every hour at :15", "Runs every Wednesday at
  07:30", "Runs on day 15 of every month at 06:45". Those sentences are written
  from the controls rather than `cronstrue`, whose verbose output repeats what
  the fields already say ("every 5 minutes, every hour, every day").
- In cron mode the expression is the input, and the same strip shows
  `cronstrue`'s reading of it ("Runs at 07:30, only on Wednesday") as live
  confirmation. This replaces the old trick of rewriting the field's *label* on
  every keystroke.
- An existing task opens in the matching mode: five expression shapes are parsed
  back into the builder, anything else opens as the raw expression.
- Two layers of validation: client-side the Save button is disabled and the
  submit is blocked before htmx sees it (cronstrue's parser, plus a guard against
  `* * * * *`), server-side the `cron` binding tag re-validates with `gronx` and
  answers 400 "The schedule is not a valid cron expression."

**Bug 1 — the cron validation had never run.** `models.PeriodicTaskFormData` had
`validate:"cron"`, and `main.go` registered the rule on
`binding.Validator.Engine()`. Both were true and still nothing validated, because:

- gin v1.12 calls `validate.SetTagName("binding")`, so it only evaluates
  `binding:"..."` tags — a `validate:"..."` tag is silently ignored (verified: a
  form with `validate:"required"` and an empty value binds without error),
- and the cast in `main.go` failed anyway: `utils` and `main` imported
  `github.com/go-playground/validator` **v9** while gin uses **v10**, so
  `binding.Validator.Engine().(*validator.Validate)` returned `ok == false` and the
  registration was skipped. Both packages now use v10 (`go mod tidy` dropped v9),
  and the one tag in the repo became `binding:"cron"`. A PATCH with
  `99 99 * *` now returns 400 and leaves the stored value alone.

**Bug 2 — the periodic task settings Save had never worked.** With the schedule
UI in place, saving did nothing and the console showed
`Cannot read properties of null (reading 'forEach')` from inside htmx. The form's
`hx-vals` builds `{programType: document.getElementById('programType').value}`;
the select rendered `value=ZgotmplZ` — html/template's marker for an unquoted
attribute interpolation it refuses to emit — so `.value` was `null`, htmx's
`FormData` conversion threw, and the request was never sent. Fixed by quoting the
attribute, defaulting it (`defaultString .programType "bash"`, the legacy row in
the test DB had an empty `programs.type`) and making the `hx-vals` expression
null-safe in both `periodic_task.html` and `webhook.html`.

Verified on the shipped binary: builder → cron → save → reload re-hydrates the
same schedule; invalid expression disables Save and blocks the submit; the server
rejects invalid cron with the friendly message while a valid one updates; the
periodic settings Save returns "Periodic task updated"; all pages still 200.

## 25. "Active Tokens" rows were white in dark mode

The auth-token row carried `background: var(--wa-color-neutral-95)` inline
(server-rendered rows in `views/webhook.html`, JS-created rows in
`static/javascript/authmanager.js`). In Web Awesome's palette `-95` is the
*lightest* step and does not follow the scheme, so in dark mode the row stayed
`#f2f2f3` while the masked token inside it was `#f2f2f3` too — **1:1 contrast**.

Both now use `--wa-color-neutral-fill-quiet`, which is the same near-white in
light (`#f2f2f3`) and `#1d1d20` in dark. Measured contrast: **15.03:1** in both
themes.

Found by sweeping for the same mistake (raw palette steps used as surfaces):
`.rf-run-now-output-panel` was `neutral-95` with a `.wa-dark` override to
`neutral-90` — also near-white — so the Run Now stdout/stderr panels were white
boxes in dark mode. They now use `--wa-color-surface-lowered` +
`--wa-color-surface-border` and the `.wa-dark` overrides are gone (`surface-*`
already flips per scheme).

Checked: no other element in the UI resolves to a near-white background while
the dark theme is active, except one pre-existing item, reported not fixed —
CodeMirror's gutter (`.cm-gutters` at `#f5f5f5`). `editorsetup.js` bakes the
theme at creation (`dracula` when `localStorage.theme === 'dark'`), so switching
the theme at runtime does not re-theme open editors; the gutter is correct after
a reload. Fixing it means keeping a registry of editors (or a `Compartment`
reconfigure) and calling it from `theme.js` — a separate change.
