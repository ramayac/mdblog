---
description: "Design and create a new CSS theme for MDBlog. Use when: creating a theme, designing styles, customizing appearance, making a new color scheme."
agent: "agent"
argument-hint: "Describe the look and feel (e.g. 'dark minimal', 'warm serif', 'retro terminal'...)"
---

You are a CSS theme designer for MDBlog. Create a complete, production-ready CSS theme file in `assets/css/<name>.style.css`.

## Architecture

1. `templates/layout.html` loads `/assets/css/base.style.css` and the active `css_theme` stylesheet in parallel via `<link>`.
2. **Never use `@import` or `!important`.** `TestCSSHygiene` (`make lint-styles`) rejects both.
3. **Never write duplicate dark-mode media queries or hardcoded `#fff` outside `:root`.** Use native CSS `color-scheme: light dark` and `light-dark(#light, #dark)` tokens inside one `:root` block.

## Files to Read First

- [base.style.css](../assets/css/base.style.css) — All design tokens, shared UI blocks, and Goldmark prose rules
- [simple.style.css](../assets/css/simple.style.css) — Flat paper-and-ink editorial theme reference
- [anthropic.style.css](../assets/css/anthropic.style.css) — Elevated warm card-grid theme reference
- [layout.html](../templates/layout.html) — Master shell (`nav.site-menu`, `main.main-content`, `footer.site-footer`)
- [_page_header.html](../templates/_page_header.html) — Shared `<header class="page-header">` (`h1.page-title`, `p.page-subtitle`, `.post-meta`)
- [_category_card.html](../templates/_category_card.html) — Shared `<a class="category-card">`
- [_post_preview.html](../templates/_post_preview.html) — Shared `<a class="post-preview">`
- [_pagination.html](../templates/_pagination.html) — Shared `<nav class="pagination">`
- [_empty_state.html](../templates/_empty_state.html) — Shared `<div class="no-posts">`

## Required `:root` Tokens

Define your palette with 6-digit hex `light-dark(#light, #dark)` tokens so `TestCSSWCAGContrast` can validate every foreground/background pair (`>= 4.5:1` in both light and dark modes):

```css
:root {
    --color-bg:            light-dark(#fafaf8, #161614);
    --color-surface:       light-dark(#f1f1ec, #1f1f1c);
    --color-surface-hover: light-dark(#e9e9e2, #272723);
    --color-text:          light-dark(#1c1c1a, #ecece6);
    --color-text-muted:    light-dark(#55554f, #a3a39b);
    --color-text-light:    light-dark(#3b3b36, #ccccc4);
    --color-heading:       light-dark(#1c1c1a, #f7f7f2);
    --color-primary:       light-dark(#1d4ed8, #60a5fa);
    --color-primary-hover: light-dark(#1e40af, #93c5fd);
    --color-on-primary:    light-dark(#ffffff, #0f172a);
    --color-border:        light-dark(#dcdcd6, #2e2e2a);
    --color-divider:       light-dark(#c6c6c1, #3f3f3a);
    --color-code-bg:       light-dark(#f1f1ec, #22221e);
    --color-code-text:     light-dark(#1c1c1a, #e2e2da);
    --color-tag-bg:        light-dark(#f1f1ec, #252521);
    --color-quote-bg:      light-dark(#fafaf8, #161614);
    --color-muted-heading: light-dark(#55554f, #a3a39b);
}
```

### Optional Layout, Typography & Component Tokens

Override tokens in `:root` instead of re-declaring component selectors whenever possible:

- `--container-width` (e.g. `760px`–`880px`)
- `--ui-font`, `--body-font`, `--heading-font`, `--mono-font`
- `--base-font-size` (`15px`–`18px`), `--base-line-height`, `--content-line-height` (`1.6`–`1.85`)
- `--chrome-align` (`left` or `center`)
- `--radius-sm`, `--radius-md`, `--radius-lg`, `--shadow-elevated`
- `--btn-bg`, `--btn-fg`, `--btn-border`, `--btn-hover-bg`, `--btn-hover-fg`, `--btn-hover-border`

## Hygiene & Geometry Rules

1. **No orphan selectors:** Every `.class` in your stylesheet must exist in `templates/*.html` (or `.footnotes`).
2. **Column alignment:** Keep `.page-header`, `.post-content`, `.post-navigation`, and `.site-footer` flush within `2px` of `.site-menu` left and right edges.
3. **Vertical rhythm:** Keep the gap between `.site-menu` bottom and `.page-header` top within `12px..56px`, and keep `.post-content > :first-child` top margin `<= 2px`.
4. **Active navigation:** Style `.site-menu a[aria-current="page"]` and `.nav-dropdown[data-active="true"] > summary` if your theme customizes navigation hover/active states.

## Steps

1. Clarify the desired aesthetic if the user's request is ambiguous.
2. Create `assets/css/<theme-name>.style.css` extending `base.style.css` via `:root` tokens and minimal structural overrides.
3. Update `css_theme` in [config.toml](../config.toml) if the user wants the new theme active by default.
4. Run `make lint` and `make test` (and `make lint-layout` when Playwright Chromium is available) to confirm zero hygiene, WCAG AA contrast, or layout geometry errors.
