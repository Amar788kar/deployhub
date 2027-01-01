# DeployHub UI design

## 1. Visual theme and atmosphere

Operator console, monochrome. Ink on paper in light mode, chalk on slate in dark mode (the default, because people use it in long sessions next to terminals). Density is close to a terminal: hairline rows, tight line height, no cards unless the content is a distinct object (the live deployment panel, the log console, a dialog). **Color is reserved for deployment state**, so any chroma on screen means a status.

## 2. Color palette and roles

All tokens are `light-dark()` pairs in `src/styles.scss`. `html[data-theme]` sets `color-scheme` (`dark`, `light` or `light dark` for system).

| Token | Light | Dark | Role |
|---|---|---|---|
| `--canvas` | `oklch(0.985 0.003 230)` | `oklch(0.165 0.006 240)` | Page background |
| `--surface-2` | `oklch(0.965 0.004 230)` | `oklch(1 0 0 / 0.045)` | Panels (live deployment), skeletons |
| `--surface-3` | `oklch(0.94 0.005 230)` | `oklch(1 0 0 / 0.07)` | Skeleton bars, pressed states |
| `--console` | `oklch(0.21 0.01 240)` | `oklch(0.125 0.006 240)` | Log console, always dark |
| `--line` / `--line-strong` | `oklch(0.9 ...)` / `oklch(0.84 ...)` | `oklch(1 0 0 / 0.075)` / `0.13` | Row separators, outlines |
| `--text` / `--text-2` / `--text-3` | `0.23` / `0.45` / `0.58` L | `0.94` / `0.74` / `0.56` L | Primary, secondary, tertiary text |
| `--accent` | `oklch(0.25 0.012 245)` | `oklch(0.96 0.004 230)` | Primary button, focus ring. Not a hue. |
| `--st-running` | `oklch(0.55 0.14 155)` | `oklch(0.78 0.15 155)` | En ligne |
| `--st-building` | `oklch(0.62 0.15 70)` | `oklch(0.83 0.14 80)` | En cours (the only animated state) |
| `--st-queued` | `oklch(0.55 0.04 250)` | `oklch(0.74 0.035 250)` | En file |
| `--st-failed` | `oklch(0.55 0.19 25)` | `oklch(0.71 0.17 25)` | Échec, errors, destructive actions |
| `--st-stopped` | `oklch(0.6 0.01 245)` | `oklch(0.58 0.01 245)` | Arrêté |

Neutrals are tinted toward hue 230 to 245 with chroma 0.003 to 0.012.

## 3. Typography rules

- UI: **Geist Variable** (Vercel, OFL). Neutral grotesque built for developer tools, with real tabular figures.
- Code, ids, SHAs, URLs, labels: **JetBrains Mono Variable** (OFL), ligatures off.
- Both are self-hosted through `@fontsource-variable/*`; no external font request.

| Role | Size | Weight | Line height | Tracking |
|---|---|---|---|---|
| Page title (h1) | 22 to 28px | 600 | 1.25 | -0.012em |
| Section title (h2) | 15px | 600 | 1.4 | normal |
| Body | 14px | 400 | 1.5 | normal |
| Secondary meta | 12 to 13px | 400 | 1.5 | normal |
| Eyebrow, column header | 11px mono | 500 | 1 | 0.06em, uppercase |
| Console | 12.5px mono | 400 | 1.65 | normal |
| Summary numbers | 26px | 600 | 1 | -0.012em, tabular |

## 4. Component stylings

- **Status badge** (`dh-status`): pill 22px high, 12% tint of the status color, 6px dot. `building` adds a pulse ring on the dot.
- **Primary button**: Material filled button, `--accent` fill, radius 6px, 40px high, `scale(0.97)` on press (`.press`, 120ms ease-out). Disabled: Material defaults.
- **Secondary**: outlined (Modifier), text buttons for row actions (Logs, Restaurer, Ouvrir).
- **Inputs**: Material outline fields, radius 6px. Errors under the field, in sentence case, in French. Server 422 messages map onto their field.
- **Tables**: no zebra, 1px `--line` between rows, mono uppercase headers, numbers right aligned and tabular. On phones rows become two-column grids.
- **Console**: always dark, 56px line-number gutter drawn with CSS counters (not selectable), system lines brighter than build output. Header shows connection state (dot + label), line count, a Reconnecter button when needed, and the auto-scroll toggle.
- **Dialog**: only for actions that change what runs (rollback, delete). Title 18px 600, the image tag in a mono block, confirm button focused, danger variant in `--st-failed`.

## 5. Layout principles

- One content column, max 1180px, padding 32/24px (24/16px on phones). Forms are 860px with a label column of 260px.
- Spacing ladder: 4, 8, 12, 16, 24, 32, 48.
- Radius scale: 4 (small tags), 6 (buttons, inputs), 10 (panels, console, dialog), pill (badges).
- Dashboard: summary strip first (orient), then the projects table (status, URL, last deployment), then the action. No hero.

## 6. Depth and elevation

Dark: luminance steps with white overlays (`0.025`, `0.045`, `0.07`). Light: background steps of at least 3% L. Only popovers and dialogs carry a shadow (`--shadow-pop`). The sticky top bar is a 92% canvas mix with a hairline, no blur.

## 7. Do's and don'ts

- Do keep chroma for statuses only. A new colored thing must be a state.
- Do show every action's acknowledgment: spinner in the button, navigation to the live logs after Déployer or Restaurer.
- Do keep the skeleton shaped like the content (table rows), never a centered spinner.
- Don't add cards around sections; use a hairline and a heading.
- Don't animate keyboard-driven changes, layout properties, or use `transition: all`.
- Don't use side-border accents, gradient text, or glass surfaces.
- Don't truncate SHAs, URLs or errors with an ellipsis; wrap them (`overflow-wrap: anywhere`).

## 8. Responsive behavior

- Breakpoints: 860px (login drops the console illustration), 720px (tables become stacked rows, summary becomes 2x2, form labels stack), 520px (top bar hides the environment tag).
- Checked at 1280, 375 and 320px with no horizontal overflow.
- Touch targets stay at least 40px: Material density is -2 for fields, button and icon-button heights are forced to 40px.

## 9. Agent prompt guide

Quick reference: canvas dark `oklch(0.165 0.006 240)`, text `oklch(0.94 0.004 230)`, line `oklch(1 0 0 / 0.075)`, accent `oklch(0.96 0.004 230)`, running `oklch(0.78 0.15 155)`, building `oklch(0.83 0.14 80)`, failed `oklch(0.71 0.17 25)`.

- "Add a column to the history table: header 11px JetBrains Mono 500 uppercase tracking 0.06em in `--text-3`; cell 14px Geist, tabular numbers, right aligned, 12px vertical padding, 1px `--line` top border."
- "Add a status to `dh-status`: pick an OKLCH color with L 0.55 (light) / 0.75 (dark), chroma under 0.16, pill 22px, 12% tint background, 6px dot. Never animate it unless the state is in progress."
- "New confirm dialog: use `confirm()` from `shared/confirm-dialog.ts`, title as a question in sentence case, body under 46ch saying what will stop or start, optional mono `detail`, `danger: true` only for data loss."
- "New empty state: `<dh-state kind=\"empty\" icon=\"...\" title=\"...\" message=\"...\">` left aligned, 28px icon in `--text-3`, max 52ch, one primary action inside."
