---
name: jocray-docs-style
description: JOCRAY documentation standard (setupercent, ai-chat2fs, sil-cloud) — product language for website landing pages, technical details only in documentation.html and the second half of docs/, README structure (banner, bold offer, navigation, flat-square badges, Why → What You Can Do → How to Use → Installation & Cross-Build → Under the Hood & Documentation → License), synchronous RU/EN bilingualism, and CHANGELOG following Keep a Changelog. Read when editing docs/, README.md, README_ru.md, CHANGELOG/, and website texts.
---

# Skill: JOCRAY documentation style

The laboratory's unified standard for the `setupercent`, `ai-chat2fs`, and `sil-cloud` repositories. Here it is described using SIL Cloud as an example and transfers one-to-one.

## 1. Audience separation

Website landing pages — `web/index.html`, `web/templates/about.html`, `web/templates/possibilities.html` — are written in lively product language: scenarios ("an old laptop in a closet", "a pocket server", "moving with a single archive"), benefits, honest boundaries. Package and file names, flags, ports, and internal jargon (PGID, watchdog, backoff, seq) are forbidden — the reader is not yet an engineer on the project.

Technical details — only in `web/templates/documentation.html` and in the second half of the Markdown documentation (`docs/`): chapter 0 is divided into "Part I. About the project and use cases" (product) and "Part II. Under the hood: architecture and code" (engineering); chapters 1–3 are engineering.

Tone: direct and honest, without marketing noise. Limitations are stated out loud ("does not replace Docker", "for your trusted code", "we say this directly rather than hiding it in fine print"). Product terms: "location"/"project", "supervision", "resource share"; technical terms — `location`, PGID, watchdog — only in the technical part.

## 2. README structure (order is mandatory)

1. Banner as the very first line: `![SIL Cloud Banner](public/image/preview/silcloud-banner.png)`; in `README_ru.md` — `silcloud-banner_ru.png`.
2. Heading `SIL Cloud` + bold one-sentence offer (what the device becomes and thanks to what).
3. Navigation line: website · version in the other language · CHANGELOG.
4. Square shields.io badges `style=flat-square` in the brand palette (`ffffff` on `050505`, inverted for JOCRAY): version, license, platform, JOCRAY. Sample: `https://img.shields.io/badge/version-0.1.1-ffffff?style=flat-square&labelColor=050505`.
5. Abbreviation expansion: SIL = Several Independent Locations.
6. First half — product: Why SIL Cloud? → What You Can Do → How to Use (RU: «Зачем нужен SIL Cloud?» → «Что умеет SIL Cloud» → «Как пользоваться»).
7. Second half — engineering: Installation & Cross-Build → Under the Hood & Documentation → License (RU: «Установка и сборка» → «Под капотом и документация» → «Лицензия»): build commands, Termux, flags table, package map, docs chapters table.

## 3. Structure of docs/ chapters

Four chapters `0.md`–`3.md`, mirrored in `docs/en/` and `docs/ru/`. Header of each chapter: heading `SIL Cloud · Глава N. …` / `SIL Cloud · Chapter N. …`, version/license/platforms line, links to website/repository/laboratory, navigation table marked "you are here" / «вы здесь». Footer: links to neighboring chapters, project website, `© 2026 JOCRAY · MIT`.

All numbers and limits must match the code: 256 MB per file / 512 MB snapshot / 10,000 files / 3,000 log lines / 300 events / 16 nodes / 5 s polling / 2 s watchdog / backoff 1→30 s (reset after 60 s) / stale commands 120 s / Telegram 3800 characters / queue 64 tasks / delivery timeout 15 s / long polling 25 s.

## 4. Bilingualism and currency

Any change to behavior, flags, limits, or API is synchronously updated in `docs/en/*.md`, `docs/ru/*.md`, `README.md`, `README_ru.md` (and on the website, if affected) and recorded in `CHANGELOG/`. One fact — one value everywhere; a discrepancy is a bug.

The source of truth for the version is `config.Version` (`internal/config/config.go`). On release, update: version lines in all chapters and both READMEs, the version badge, the hero badge and stats on the website, `lastmod` in `public/sitemap.xml`, and the CHANGELOG entry.

English — a natural translation, not literal machine translation; Russian — lively, with «…» quotation marks and em dashes, as in the existing chapters. Examples use placeholders only (`my-secret`, `123456789:AA…`); real tokens, `chat_id`, and the contents of `daemon.json` / `settings.json` are never published.

## 5. CHANGELOG/

Format Keep a Changelog 1.1.0 + SemVer (links to both standards in the index). Release entries live in individual files (`CHANGELOG/vX.Y.Z.md`); the directory index `CHANGELOG/README.md` lists all releases. Each release file starts with `# [X.Y.Z] - YYYY-MM-DD` and uses sections Added / Changed / Fixed / Removed. Items — with a bold lead-in ("Device cluster (`internal/cluster`): …"), describe behavior and boundaries, not diffs; constants, limits, and data compatibility are mentioned.

## 6. Related skills

- Website markup and `data-ru`/`data-en` strings — `.agents/skills/bw-embedded-ui/SKILL.md`.
- Russian Go comments and API errors — `.agents/skills/pure-go-stdlib/SKILL.md`.