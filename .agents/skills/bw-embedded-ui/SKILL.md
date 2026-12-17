---
name: bw-embedded-ui
description: SIL Cloud frontend rules — fixed premium Black & White theme (deep black 050505, pure white ffffff) with no theme switcher, zero CDN and zero bundlers, Vanilla JS 'use strict' and modular CSS/JS, console via go:embed, XSS safety via textContent and h(), six UN-language data-ru/data-en/data-es/data-fr/data-ar/data-zh strings on the website (RTL for Arabic). Read when editing the embedded console app/static/ and the website web/.
---

# Skill: Black & White embedded UI (console and website)

Two showcases, one set of rules: the embedded console `app/static/` (embedded into the binary)
and the static website `web/` + `public/` (GitHub Pages).

## 1. Fixed Black & White palette

The theme is one and forever. **The theme switcher is strictly forbidden**: do not add a toggle,
`data-theme`, alternative palettes via `prefers-color-scheme`, and do not bring back the
`sil_theme` key (the console erases it on startup). `color-scheme: dark`,
`<meta name="theme-color" content="#050505">`.

| Token | Value | Role |
| --- | --- | --- |
| `--bg` | `#050505` | deep black background |
| `--panel` | `#0d0d0f` | panels and cards |
| `--panel-elevated` | `#141417` | modals, elevated surfaces |
| `--field` | `#08080a` | input fields, log terminal, code blocks |
| `--text` / `--text-soft` / `--muted` | `#ffffff` / `#d6d6da` / `#8e8e93` | typography |
| `--border` / `--border-hover` | `rgba(255, 255, 255, 0.1)` / `rgba(255, 255, 255, 0.28)` | thin borders |
| `--glass` | `rgba(5, 5, 5, 0.82)` | frosted glass header (+ backdrop blur 16px) |
| `--ok` / `--warn` / `--danger` | `#32d74b` / `#ffd60a` / `#ff453a` | statuses and alerts only, not decoration |

Primary buttons (`.btn-primary`), active tabs/pills, and resource meters — pure white
`#ffffff` with black text `#050505`; hover — white glow `--glow`. Border radii 18/22px,
soft black shadows. Do not introduce new colors: reuse variables from `style.css`
(console) and `base.css` (website); `cluster.css` is loaded after `style.css` and uses its variables.

## 2. Zero CDN & Zero Bundlers

- No external requests: CDN fonts (Google Fonts, etc.), icon libraries,
  CSS/JS frameworks, npm, bundlers, and transpilation are forbidden. Only pure HTML5,
  modular CSS, and Vanilla JS with `'use strict'` in every file.
- Website fonts — local JOCRAY (`public/fonts/JOCRAY-Regular.woff2`, `JOCRAY-Bold.woff2`,
  `@font-face` in `base.css`); console — local/system stack `--font-sans` / `--font-mono`.
  Icons — inline SVG or Unicode glyphs.
- The console is embedded into the binary: `//go:embed static` in `app/embed.go`. A new asset goes
  into `app/static/` and is included by a relative path — there are no files next to the binary.
- Console CSP: `script-src 'self'` — no inline scripts or `eval` in `app/static/index.html`;
  styles via classes in CSS files (`style-src` allows unsafe-inline, but don't overuse it).
- The website on Pages lives under the `/sil-cloud/` prefix: all links and assets are relative
  (`templates/…`, `../css/…`), root paths `/…` are forbidden. `deploy.yml` checks
  required assets (fonts, logos, banners) and the resolvability of internal links —
  don't break these checks.

## 3. Modularity: don't mix everything into one file

Console (`app/static/`), the load order in `index.html` matters:

| File | Responsibility |
| --- | --- |
| `utils.js` | shared state `TOKEN`/`NODE`, `$`, DOM helper `h()`, `api()`, `toast`, formatters, `withNode` |
| `dialogs.js` | modals: location editor, live logs, file manager |
| `app.js` | cluster/location state, `/api/*` polling (2 s), cards, events, token screen, `sil:state` bus |
| `cluster.js` | device pills, resource summary, "Integrations and nodes" modal (subscribed to `sil:state`) |
| `style.css` → `cluster.css` | base theme → cluster styles on top of its variables |

Website (`web/`): `css/base.css` (fonts, variables, buttons) → `css/layout.css` (header,
navigation, footer) → `css/components.css` (hero, cards, code, tabs, tables);
`js/i18n.js` (RU/EN) is loaded before `js/ui.js` (menu, `#docs-N` tabs, copy
to clipboard, reveal animations). A new area of responsibility — a new module, not growth of an existing file.

## 4. Security: XSS and tokens

- User and API strings (names, slug, commands, logs, errors, node names) are inserted
  only via `textContent` / the `text` attribute of the `h()` helper. `innerHTML` for such data is
  forbidden. On the website, `data-i18n-html` is allowed only for trusted static markup
  from the repository (for example, links in the "Next" blocks).
- Requests — via `api()` (`Authorization: Bearer` and `X-SIL-Node` headers); navigation
  links (download, export, open app) — via `withNode()` and `?token=`,
  because headers can't be set there. A `401` response → `showGate()`.
- The token lives in `localStorage` (`sil_token`) and a cookie; the "Log out" button clears both.
  Tokens are not logged and do not get into DOM text.

## 5. Localization and accessibility

- Website `web/`: every string is duplicated in `data-ru` and `data-en`; attributes —
  `data-ru-alt`/`data-en-alt`, `…-title`, `…-placeholder`, `…-aria-label`, `…-content`;
  banners — `data-ru-src="…/silcloud-banner_ru.png"` and `data-en-src="…/silcloud-banner.png"`.
  Switching is handled by `i18n.js` (`<html lang>`, `localStorage sil_site_lang`);
  a new string without both versions is a bug.
- Console `app/static/` — Russian-language (`STATE_RU` dictionary, etc.); do not add i18n to the console.
- Accessibility: `prefers-reduced-motion` is respected, `:focus-visible` is noticeable, modals —
  native `<dialog>.showModal()`, mobile breakpoints 680px (console) and 960/680px (website),
  sticky headers via `--top-h` / `--header-h`.

## 6. Check before delivery

- Build the daemon, open the console, click "Demo": card, live logs, files, settings,
  node switching, and `/loc/<slug>/` work; in Network — not a single external request.
- Website: go through the asset/link checks from `.github/workflows/deploy.yml`, switch RU/EN
  on all four pages (including the banner and alt texts), check the `#docs-N` tabs
  and command copying.