# Homepage plan (platform Stage 6)

Superseded by ADR 0066 for the release, mirror and site parts.

Run brief and state: in the operator's private notes. Decision: [ADR 0020](../adr/0020-homepage.md) (Proposed). Stage 7 builds the page; publishing it moves to a later **Stage 9** (operator answer below).

## 1. Inventory (2026-10-29)

| Fact | Source |
|---|---|
| The homepage lives in the private root `umbra` | ADR 0045 |
| The root stays private until Phase 5 | P3 |
| GitHub Pages is not enabled on `robert-rocker/umbra`; Pages on a private repo needs a paid plan | `gh api repos/robert-rocker/umbra/pages` → 404; GitHub plan docs |
| Public today: `umbra-bootstrapper`, `omarchy-umbra-theme`; private: `umbra`, `umbra-ai`, and the operator's private notes | Stage 5 anonymous-clone check |
| The one-liner works today: `raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh` returns 200 | Stage 5 |
| `install.sh` clones the bootstrapper at `UM_BRANCH` (default `main`) | `bootstrapper/install.sh` |
| Brand: tokens, four SVG logos, fonts Chakra Petch / IBM Plex Sans / JetBrains Mono, 70/20/7/3 proportion | `brand/README.md` |
| Dependencies only when needed | D5 |

## 2. Operator decisions

Stage 6 answers (2026-10-29, `AskUserQuestion`, verbatim):

| Id | Question | Answer |
|---|---|---|
| O1 build | How should the Umbra homepage be built? | "Plain static HTML (Recommended)" |
| O1 hosting | Where does the homepage live, and what is the install URL? | "I'll change the repo to public when testing completes, so it'll be option 1 eventually. Let's defer this to a documented future stage 9" |
| Install pin | Should the one-liner install the bootstrapper's `main` branch or the latest release tag? | "main (Recommended)" |

Option 1 of the hosting question: build in the private root and publish only `site/` to a new public repo on GitHub Pages; the install URL stays the raw GitHub URL of `umbra-bootstrapper/install.sh`; no domain.

## 3. Content

One page, `site/index.html`, in this order:

1. **Hero:** the Eclipse logo, "Umbra", the tagline *Dark by default. Sharp by design.*, and the one-liner with a copy button:
   ```sh
   curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
   ```
   Below it, a "read it first" variant: download, read, then run `bash install.sh`.
2. **What Umbra is:** three short points: one command on WSL, native Ubuntu/Arch and Omarchy; a component selector (shell, prompt, editor, tools, desktop, Umbra AI); one palette everywhere, generated from the brand tokens.
3. **Platforms:** a table: WSL Ubuntu/Arch, native Ubuntu/Arch (with Ghostty and the font), Omarchy (theme + zsh/starship add-ons, ADR 0011).
4. **The four repos:** `umbra` (umbrella, private), `umbra-bootstrapper` (public, linked), `umbra-ai` (private: "available with access"), `omarchy-umbra-theme` (public, linked). Private repos are named but not linked (a link would 404 for visitors).
5. **Omarchy theme:** the preview image, the colors as swatches, the install commands:
   ```sh
   omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git
   omarchy theme set umbra
   ```
   and "or Install > Style > Theme".
6. **Screenshots:** the theme preview (a placeholder until the operator's screenshot, Stage 7) and the two wallpapers, downscaled.
7. **Footer:** licenses (MIT code and config, CC BY 4.0 images), links to the two public repos.

Text in English (R9). No analytics, no cookies, no third-party requests: fonts are named in a fallback stack and not loaded from a CDN.

## 4. Build (O1: plain static HTML)

| Path (root `umbra`) | What | Source |
|---|---|---|
| `site/index.html` | the page, hand-written | — |
| `site/style.css` | layout, hand-written; colors only through CSS variables | — |
| `site/tokens.css` | `:root { --void: …; … }` from `brand/tokens/umbra.json` | `themes/generate.py` (new output, `--check` covers it) |
| `site/assets/eclipse.svg` | logo | byte copy of `brand/logo/eclipse.svg` by the generator |
| `site/assets/umbra-preview.webp`, `site/assets/wallpaper-*.webp` | images, ~1200 px wide | `magick … -strip -resize '1200>' -quality 80` from the theme repo (Stage 7; P9's conversion) |

- Local preview: `python3 -m http.server -d site 8000`.
- Link check: `scripts/site-check.sh` (python3 stdlib): every local `href`/`src` exists; every external link is one of the allowed public URLs; with network, each external URL answers 200 (the private repos are never linked).
- `verify.sh` gains a `site` stage: offline part of the link check, `tokens.css` current, no color outside the tokens.
- No new tools (D5); `magick` is already a Stage 0 tool.

## 5. Install URL

- The page shows `https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh`, pinned to **`main`** (operator answer). `install.sh` then clones `main`.
- Rollback or a fixed version: `UM_BRANCH=<tag>` (documented on the page under "read it first"; tags start in Stage 8).
- No short URL and no copy of `install.sh` on the site, so nothing can drift from the bootstrapper.

## 6. Hosting: deferred to Stage 9

Stage 7 builds and checks the page locally and prepares the omarchy-site PR; it does **not** publish the homepage (its step 3 moves here). Stage 9, documented now and run later:

1. **Trigger:** the operator has finished testing the published repos and asks for Stage 9.
2. **Repo:** a new public repo holding only the built `site/` (name proposed: `umbra-site`), served by GitHub Pages from `main` at `https://robert-rocker.github.io/umbra-site/`. If the operator makes the root `umbra` public instead, Pages can serve the root's `site/` directly and no deploy repo is needed. Making the root public needs its own full-history audit first (Stage 5 rules: `scripts/publication-audit.sh`, Gate P), since its history holds private material that the two public repos never had.
3. **Audit:** `publication-audit.sh` (then in the operator's private routines, ADR 0027) on the deploy repo (or the root), clean or every finding accepted.
4. **Gate:** print what becomes public; stop for `approved: publish homepage`.
5. **Publish:** create the repo private, push, enable Pages, make it public; check the page URL answers 200 and the link check passes against the live URL.
6. **Commit:** `chore(platform): publish homepage`.

## 7. Stage 7 changes from this plan

| Stage 7 step | Change |
|---|---|
| 1 Build homepage | as planned: `site/`, local preview, link check |
| 2 omarchy.org listing | deferred by the operator (2026-10-29: "defer the PR for Omarchy until testing completes and can provide a preview.png"); runs with Stage 9 once the screenshot exists |
| 3 Publish homepage | moved to Stage 9 |
| Gate 7 | homepage link check passes locally; omarchy-site PR recorded as deferred; approvals recorded |

## 8. ADR compliance

| Item | Governing ADR/decision | Compliant? | Action |
|---|---|---|---|
| Homepage source in the root | 0045 | yes | `site/` in the root |
| Root private until Phase 5 | P3 | yes | hosting deferred to Stage 9; making the root public needs its own audit and approval |
| Colors from the tokens only | 0013, P6 | yes | `tokens.css` generated; `verify.sh` `site` stage checks |
| No new dependencies | D5, L6 | yes | HTML/CSS by hand, python3 stdlib checks, `magick` already present |
| Docs in English | R9 | yes | page in English |
| Public data only | R1 | yes | private repos named but not linked; no personal data, no vault content |
| Remote operations only with approval | R4, §5 | yes | Stage 9 gate `approved: publish homepage` |
| Every decision an ADR | R7 | yes | ADR 0020 (Proposed) |

## 9. Stage 9 status (moved from `docs/platform/STATE.md`, housecleaning Part 4)

Platform run Stages 0–8 are done (`v0.3.0`). The run record is archived in the operator's private notes. Stage 9 stays open (housecleaning decision 3).

| Item | Status | Waits for |
|---|---|---|
| Re-run `site-assets.sh` with the real `preview.png` | open | operator testing of the published repos and `preview.png` |
| Publish the homepage (§6 hosting) | open | the item above; its own approval |
| omarchy-site listing PR (P9) | open (deferred 2026-10-29: "defer the PR for Omarchy until testing completes and can provide a preview.png") | the items above; its own approval |
| Theme tag `v1.0.0` | held | Stage 9 |
