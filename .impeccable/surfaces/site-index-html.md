---
version: 1
slug: "site-index-html"
primary_target: "site/index.html"
related_targets: []
---

# Surface Brief: Promptbook Landing & Compact Use-Case Docs

- **Primary target:** `site/index.html`
- **Approved comp:** `.impeccable/mocks/decision/canon.png`
- **Visitor mode:** Persuade (single-page open-source CLI/TUI landing page with integrated compact use-case documentation)
- **Audience & job:** Terminal/tmux developers pairing with AI coding agents who want to evaluate Promptbook in seconds, copy the install commands (`go install` + `promptbook skill install`), and verify how the TUI, `--agent=<name>` CLI, storage, and keybindings work.
- **Primary action:** Copy `go install github.com/gcg/promptbook/cmd/promptbook@latest` and `promptbook skill install --target=claude` (or switch target agent), and explore the GitHub repo / inline use-case docs.
- **Craft bar:** Zellij, Neovim, and Starship — clean open-source CLI/TUI project sites focused on quickstart, honesty, and dense reference clarity.
- **Constraints:** Plain static HTML/CSS/JS in `site/` (zero build step, GitHub Pages via `.github/workflows/`), strictly faithful to `README.md`, real dark/light TUI screenshots (`docs/screenshots/tui-dark.png`, `docs/screenshots/tui-light.png`), no SaaS hype or invented metrics.

## Direction contract

- **THESIS:** Promptbook’s single page earns developer trust in ten seconds by putting the real install command, the real Charm TUI, and the real `.promptbook/` human-and-agent workflow front and center — refusing bloated SaaS marketing copy, fake social proof, and multi-page doc mazes.
- **OWN-WORLD:** Deep charcoal canvas (`#0F1117`), elevated slate panels (`#181B24`) with crisp 1px hairlines (`#2A3040`), high-contrast off-white ink (`#E6EDF3`), muted secondary slate (`#8B949E`), and clean terminal blue (`#58A6FF`) paired with Promptbook’s real ANSI priority dots (coral high, amber normal, blue low). Sharp sans-serif display headings paired with tabular monospace for commands, YAML frontmatter, and keybindings.
- **STORY:** A developer immediately understands what Promptbook is (one local `.promptbook/` folder shared live between a human TUI and strict `--agent` CLI), copies the `go install` and `skill install` commands, sees real dark/light TUI screenshots and live file format, and scans all core use cases (solo tmux TUI, multi-agent isolation, local vs. git-tracked storage, CLI & keybinding reference) on one fast page.
- **FIRST VIEWPORT:** Sticky minimal top bar (`Promptbook` mark + links for Install, TUI, Agent CLI, Storage, Keybindings + GitHub), bold headline and two-line factual summary, unmistakable copyable `go install` + `promptbook skill install` bar with working Copy button, and the real Charm TUI preview visible above the fold leading directly into the compact use-case docs below.
- **FORM:** The Category Standard (open-source CLI/TUI canon, craft bar: Zellij / Neovim / Starship), standing exit chosen deliberately (`canon`), `seed:5ad81d2489153bf4`.
- **FINISH:** unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
