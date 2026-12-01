---
name: Promptbook
description: Dark, crisp, terminal-native design system for a local Markdown prompt notebook and CLI/TUI.
colors:
  terminal-blue: "#5ba5f6"
  terminal-blue-hover: "#74b4f8"
  terminal-blue-ink: "#0d1117"
  canvas-charcoal: "#0f1117"
  surface-slate: "#161a23"
  card-slate: "#181b24"
  terminal-well: "#12171b"
  chip-slate: "#1e2330"
  border-subtle: "#282e3b"
  border-strong: "#373f50"
  ink-primary: "#f1f2f3"
  ink-secondary: "#a5aab2"
  ink-muted: "#8d94a0"
  status-included: "#7ec699"
  status-excluded: "#f2777a"
typography:
  display:
    fontFamily: "Menbere, system-ui, -apple-system, sans-serif"
    fontSize: "clamp(26px, 2.35vw, 35px)"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Menbere, system-ui, -apple-system, sans-serif"
    fontSize: "24px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  title:
    fontFamily: "Menbere, system-ui, -apple-system, sans-serif"
    fontSize: "17px"
    fontWeight: 700
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  body:
    fontFamily: "Menbere, system-ui, -apple-system, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: "0em"
  label:
    fontFamily: "JetBrains Mono, ui-monospace, SFMono-Regular, monospace"
    fontSize: "12px"
    fontWeight: 700
    lineHeight: 1.4
    letterSpacing: "0.04em"
  code:
    fontFamily: "JetBrains Mono, ui-monospace, SFMono-Regular, monospace"
    fontSize: "12.5px"
    fontWeight: 400
    lineHeight: 1.65
    letterSpacing: "0em"
rounded:
  xs: "4px"
  sm: "6px"
  md: "8px"
  lg: "10px"
  xl: "12px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "16px"
  lg: "24px"
  xl: "36px"
  2xl: "64px"
components:
  button-primary:
    backgroundColor: "{colors.terminal-blue}"
    textColor: "{colors.terminal-blue-ink}"
    typography: "{typography.body}"
    rounded: "7px"
    padding: "8px 18px"
  button-primary-hover:
    backgroundColor: "{colors.terminal-blue-hover}"
    textColor: "{colors.terminal-blue-ink}"
  button-secondary:
    backgroundColor: "{colors.chip-slate}"
    textColor: "{colors.ink-primary}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "4px 10px"
  tab:
    backgroundColor: "{colors.chip-slate}"
    textColor: "{colors.ink-secondary}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "5px 11px"
  tab-active:
    backgroundColor: "{colors.terminal-blue}"
    textColor: "{colors.terminal-blue-ink}"
  card:
    backgroundColor: "{colors.card-slate}"
    textColor: "{colors.ink-primary}"
    rounded: "{rounded.xl}"
    padding: "22px 24px"
  chip:
    backgroundColor: "{colors.chip-slate}"
    textColor: "{colors.ink-secondary}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "4px 9px"
  code-box:
    backgroundColor: "{colors.terminal-well}"
    textColor: "{colors.ink-primary}"
    typography: "{typography.code}"
    rounded: "{rounded.md}"
    padding: "14px 16px"
  install-bar:
    backgroundColor: "{colors.surface-slate}"
    textColor: "{colors.ink-primary}"
    rounded: "{rounded.lg}"
    padding: "13px 16px 13px 20px"
  nav-header:
    backgroundColor: "{colors.canvas-charcoal}"
    textColor: "{colors.ink-secondary}"
    height: "62px"
---

# Design System: Promptbook

## Overview

**Creative North Star: "The Terminal Workbench"**

Promptbook's visual system speaks the native language of open-source CLI and TUI tools—dark, quiet, high-contrast, and immediately scannable. Every surface is calibrated for developers who spend their day inside `tmux` splits and code editors: no decorative gradients, no drop shadows, and no marketing ornament competing with commands, YAML frontmatter, or keybindings.

Hierarchy is carried by stepped charcoal luminance, crisp 1px hairlines, and a single saturated terminal blue reserved for interactive triggers, active states, and keyboard hints. Self-hosted geometric sans (`Menbere`) gives headings and explanations calm clarity, while `JetBrains Mono` anchors commands, file layouts, paths, and tabular reference rows.

**Key Characteristics:**
- Stepped dark charcoal surfaces separated by 1px slate hairlines rather than drop shadows.
- Single primary accent (`terminal-blue`) focused strictly on copy actions, active selections, focus outlines, and `<kbd>` hints.
- Self-hosted `Menbere` + `JetBrains Mono` pairing with tabular numerals in logs and reference tables.
- Dense, single-column-to-split-grid reference layout built for fast scanning and copy-paste utility.

## Colors

A dark, low-glare charcoal foundation paired with a single terminal blue accent and two restrained semantic status tones for agent queue filtering.

### Primary
- **Terminal Blue** (`#5ba5f6`): Primary action fills (Copy button), active tab and prompt list selections, focus-visible rings (`2px solid`), prompt sigils (`$`), active pane labels, and `<kbd>` keycap ink.
- **Terminal Blue Hover** (`#74b4f8`): Hover fill for primary buttons.
- **Terminal Blue Ink** (`#0d1117`): High-contrast dark ink placed directly on Terminal Blue fills for buttons, active tabs, and selected prompt rows.

### Neutral
- **Canvas Charcoal** (`#0f1117`): Page background (`html`, `body`), scrollbar track, and translucent sticky header backdrop (`rgba(15, 17, 23, 0.94)` with `8px` blur).
- **Surface Slate** (`#161a23`): Elevated utility chrome—the hero install bar and screenshot toolbar.
- **Card Slate** (`#181b24`): Primary container fill for documentation panels, use-case cards, and screenshot frames.
- **Terminal Well** (`#12171b`): Recessed dark well for the interactive TUI preview window, code blocks, and screenshot figures.
- **Chip Slate** (`#1e2330`): Compact interactive and inline container fill for command chips, inactive tabs, inline `<code>`, `<kbd>` badges, and secondary copy buttons.
- **Border Subtle** (`#282e3b`): Default 1px structural hairline for cards, code boxes, table rows, section dividers, and header/footer rules.
- **Border Strong** (`#373f50`): Emphasized 1px frame for the interactive TUI window, secondary copy buttons, and hovered tab outlines.
- **Ink Primary** (`#f1f2f3`): Primary headings, body emphasis, code text, and hovered navigation links.
- **Ink Secondary** (`#a5aab2`): Body copy, descriptions, table values, navigation links, and inactive list items.
- **Ink Muted** (`#8d94a0`): Table column headers, code comments, timestamps, and secondary pane metadata.

### Semantic Status
- **Status Included** (`#7ec699`): Positive match indicator in the agent isolation contract table (`Included`).
- **Status Excluded** (`#f2777a`): Strict exclusion indicator in the agent isolation contract table (`Strictly excluded`).

### Named Rules
**The Single Accent Rule.** Terminal Blue (`#5ba5f6`) is the only brand accent on the canvas. Use it for primary actions, active selections, focus rings, and keyboard affordances—never for decorative fills, large banners, or body text.

**The Semantic Restraint Rule.** Status Included (`#7ec699`) and Status Excluded (`#f2777a`) appear strictly on boolean contract outcomes, never as general decorative highlights.

## Typography

**Display Font:** Menbere (self-hosted WOFF2, weights 400 and 700; fallback `system-ui, -apple-system, sans-serif`)
**Body Font:** Menbere (self-hosted WOFF2, weights 400 and 700; fallback `system-ui, -apple-system, sans-serif`)
**Label/Mono Font:** JetBrains Mono (self-hosted WOFF2, weights 400 and 700; fallback `ui-monospace, SFMono-Regular, monospace`)

**Character:** Compact, technical, and unsentimental. Tight negative tracking on bold Menbere headings creates crisp editorial anchors above dense JetBrains Mono commands, YAML blocks, and keybinding tables.

### Hierarchy
- **Display** (700, `clamp(26px, 2.35vw, 35px)`, line-height `1.2`, tracking `-0.02em`, `text-wrap: balance`): Hero headline only.
- **Headline** (700, `24px`, line-height `1.25`, tracking `-0.02em`): Top-level documentation section headings (`h2`).
- **Title** (700, `16px`–`17px`, line-height `1.35`, tracking `-0.01em`): Panel titles (`h3`), use-case card headings, and feature headings.
- **Body** (400, `13.5px`–`15px`, line-height `1.5`): Section subtitles (`15px`, max `72ch`), panel notes and descriptions (`14px`, max `65ch`), and card summaries (`13.5px`).
- **Label** (700, `12px`, line-height `1.4`, tracking `0.04em`): Uppercase table headers, TUI pane labels, tab labels, command chips, and `<kbd>` keycaps.
- **Code** (400, `12.5px`–`13px`, line-height `1.6`–`1.65`): Install commands, multi-line shell snippets, YAML frontmatter examples, and workspace trees.

### Named Rules
**The Tabular Reference Rule.** Apply `font-variant-numeric: tabular-nums` to all reference tables and activity logs so timestamps, flags, and aligned rows scan cleanly without horizontal jitter.

**The Self-Hosted Font Rule.** Load `Menbere` and `JetBrains Mono` from local WOFF2 files with `font-display: swap` and explicit `latin` / `latin-ext` unicode ranges—never depend on external font CDNs at runtime.

## Layout

A centered, max-width document layout with a fluid hero stage and disciplined multi-column documentation grids that collapse cleanly for narrow viewports.

- **Containers:** Header, docs shell, and footer cap at `1376px`; the hero caps at `1440px`. Desktop horizontal gutters are `116px` in the docs shell and footer, `36px` in the header, and `clamp(36px, 8.5vw, 122px)` in the hero.
- **Hero Stage:** Vertically stacked, centered column (`hero-copy` max `1020px`, `install-bar` at `min(54vw, 778px)`, interactive `tui-window` at `min(68vw, 978px)`), anchored at the bottom by a 3-column `usecase-strip` (`18px` gap).
- **Documentation Grids:** Alternating 2-column (`doc-grid-2`, `20px` gap) and 3-column (`doc-grid-3`, `20px` gap) CSS Grids with `align-items: start`, plus a 2-column `feature-list` (`18px` row / `28px` column gap).
- **Vertical Rhythm:** Documentation sections separate via `56px` top margin, a `1px` subtle hairline, and `64px` top padding (`scroll-margin-top: 72px` to clear the `62px` sticky header).
- **Responsive Breakpoints:**
  - `<= 1100px`: Horizontal gutters tighten to `36px` across hero, docs, and footer; 3-column keybinding grids collapse to a single column.
  - `<= 860px`: Horizontal gutters tighten to `20px`; top nav links hide (single-page scroll); hero headline locks to `26px`; install bar stacks vertically with a full-width copy button; interactive TUI panes, 2-column doc grids, use-case strip, and feature lists collapse to single-column stacks.

## Elevation & Depth

Promptbook is strictly flat—there are **zero `box-shadow` declarations** in the entire system. Depth and containment are communicated solely through stepped dark luminance (`#0f1117` canvas → `#12171b` recessed terminal wells → `#161a23` utility bars → `#181b24` cards → `#1e2330` chips) reinforced by 1px hairline borders (`#282e3b` subtle, `#373f50` strong). The only translucent layer is the sticky site header (`rgba(15, 17, 23, 0.94)` with `backdrop-filter: blur(8px)`), keeping scrolling content subtly anchored beneath the bar.

### Named Rules
**The Zero-Shadow Rule.** Never add drop shadows or glowing blur halos to cards, buttons, or terminal windows. Separate layers by luminance step and 1px hairline contrast.

## Shapes

Controlled, functional rounding scaled strictly by container size—tight enough to feel terminal-native, soft enough to avoid harsh raw rectangles.

- **Micro (`4px`):** Inline `<code>`, `<kbd>` badges, status/agent pills, and selectable prompt list rows.
- **Compact (`6px`):** Inner TUI panes, command chips, tab buttons, and inline copy buttons.
- **Action (`7px`):** Primary hero Copy button.
- **Well (`8px`):** Multi-line code boxes.
- **Shell (`10px`):** Hero install bar and interactive TUI window frame.
- **Panel (`12px`):** Documentation panels, use-case cards, and real TUI screenshot frames.
- **Borders:** Always `1px solid`, defaulting to `border-subtle` (`#282e3b`) and stepping up to `border-strong` (`#373f50`) or `terminal-blue` (`#5ba5f6`) on hover or primary window chrome.

## Components

### Buttons
Crisp, utilitarian actions designed around immediate clipboard feedback.
- **Primary (`Copy`):** Gently rounded (`7px` radius), solid Terminal Blue (`#5ba5f6`) fill with Terminal Blue Ink (`#0d1117`), `700` weight `14px` Menbere, `8px 18px` padding, no border. Hover shifts to `#74b4f8` (`140ms ease`); active depresses `translateY(1px)` (`120ms ease`).
- **Secondary (`mini-copy`):** Compact (`6px` radius), Chip Slate (`#1e2330`) fill with `1px solid` Border Strong (`#373f50`), `12px` bold Ink Primary, `4px 10px` padding, pinned `10px` from top-right inside code boxes. Hover shifts border and text to Terminal Blue (`140ms ease`).

### Tabs
Monospace segmented switches for agent skill targets and dark/light screenshot modes.
- **Style:** Compact (`6px` radius), Chip Slate (`#1e2330`) fill, `1px solid` Border Subtle (`#282e3b`), `12px` JetBrains Mono in Ink Secondary, `5px 11px` padding.
- **States:** Hover lifts text to Ink Primary and border to Border Strong. Active state fills solid Terminal Blue (`#5ba5f6`) with Terminal Blue Ink (`#0d1117`), bold weight, and matching blue border.

### Chips & Pills
Inline technical signifiers for commands, agents, statuses, and keycaps.
- **Command Chips:** `6px` radius, Chip Slate fill, `1px solid` Border Subtle, `12px` JetBrains Mono, `4px 9px` padding, pinned to the bottom-left of use-case cards.
- **TUI Pills:** `4px` radius, `12px` JetBrains Mono, `2px 7px` padding—agent pills use translucent Terminal Blue (`rgba(91, 165, 246, 0.18)`) with Terminal Blue ink; status pills use dark slate (`#252b36`) with Ink Secondary.
- **Keycaps (`<kbd>`):** `4px` radius, Chip Slate fill, `1px solid` Border Subtle, `12px` JetBrains Mono in Terminal Blue, `1px 5px` padding.

### Cards / Containers
Quiet, hairline-framed surfaces that group related workflows without visual noise.
- **Documentation Panels:** `12px` radius, Card Slate (`#181b24`) background, `1px solid` Border Subtle, `22px 24px` padding.
- **Use-Case Cards:** Same base geometry (`12px` radius, `20px 22px 18px` padding) as clickable anchor cards; hover shifts border to Terminal Blue and subtly brightens the fill (`#1b1f2a`, `140ms ease`).
- **Screenshot Frame:** `12px` radius, Card Slate shell with a Surface Slate (`#161a23`) toolbar separated by a 1px bottom hairline over a Terminal Well (`#12171b`) image figure.

### Code Blocks & Install Bar
Recessed dark wells built for clean reading and one-click copying.
- **Install Bar:** `10px` radius, Surface Slate (`#161a23`) fill, `1px solid` Border Subtle, `13px 16px 13px 20px` padding, horizontal flex pairing `13px` JetBrains Mono commands (with non-selectable Terminal Blue `$` sigils) and a Primary Copy button.
- **Code Box:** `8px` radius, Terminal Well (`#12171b`) fill, `1px solid` Border Subtle, `14px 16px` padding, `12.5px` JetBrains Mono (`1.65` line-height) with `60px` right clearance for the pinned secondary Copy button.

### Navigation
Minimal sticky top bar (`62px` height) with translucent Canvas Charcoal backdrop (`8px` blur) and a 1px subtle bottom hairline. Left-aligned inline SVG terminal mark (`26px`, Terminal Blue) + bold `20px` wordmark; centered `14px` Ink Secondary section links (`28px` gap) transitioning to Ink Primary on hover; right-aligned external GitHub link with inline `15px` arrow SVG. On viewports `<= 860px`, center section links hide to keep the bar uncluttered on a single-scroll page.

### Interactive Terminal TUI Preview
Signature above-the-fold component (`10px` radius, Terminal Well fill, `1px solid` Border Strong). Features a `3-column` chrome bar (`#14191e`) with three neutral `#3d4452` dots and centered workspace path, a `36% / 64%` split-pane body (`6px` radius bordered panes), keyboard-navigable prompt rows (`j`/`k` and arrow keys, active row filled with Terminal Blue), a live Markdown steps + tabular activity log preview, and a bottom keybinding footer.

### Reference Tables
Full-width, border-collapsed `13px` tables with `tabular-nums`, `12px` uppercase muted headers (`0.04em` tracking), `1px` subtle bottom row hairlines (omitted on the final row), non-wrapping first column in Ink Primary, and horizontal scroll wrappers for narrow viewports.

## Do's and Don'ts

### Do:
- **Do** preserve the stepped charcoal luminance hierarchy (`#0f1117` → `#12171b` → `#161a23` → `#181b24` → `#1e2330`) and separate surfaces with `1px` hairlines (`#282e3b` or `#373f50`).
- **Do** reserve Terminal Blue (`#5ba5f6`) for interactive triggers, active selections, focus-visible rings (`2px solid`), prompt sigils, and `<kbd>` hints.
- **Do** use `JetBrains Mono` with `tabular-nums` for commands, file paths, YAML examples, activity logs, and reference tables.
- **Do** keep every interactive control keyboard-accessible with the global `2px solid #5ba5f6` focus-visible outline (`2px` offset) and short (`120ms`–`140ms`) transitions.
- **Do** inline small icons as clean monochrome SVGs inheriting `currentColor`.

### Don't:
- **Don't** add `box-shadow`, outer glow effects, or background gradients to cards, buttons, or terminal frames.
- **Don't** introduce additional brand accent colors or decorative status badges outside the two semantic contract states (`#7ec699` / `#f2777a`).
- **Don't** load fonts from third-party CDNs or fall back to generic system display fonts when `Menbere` and `JetBrains Mono` WOFF2 assets are bundled locally.
- **Don't** use oversized pill radii (`9999px`) on buttons, tabs, or cards; stay within the `4px`–`12px` technical radius scale.
