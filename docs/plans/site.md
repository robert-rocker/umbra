# Site plan (release Phase 2)

Superseded by ADR 0066 for the release, mirror and site parts.

**State:** built in `web/`, not published (2026-11-15). Supersedes the one-page homepage of [homepage.md](homepage.md) and `site/`, which stay in place until this one is live. Publishing is issue R-16 of the [release plan](../release/v1.0-plan.md) and needs its own approval.

## 1. Decisions

| Question | Answer | From |
|---|---|---|
| Hero | **A, "Totality"** | operator, 2026-11-15 |
| Scope of v1.0 | the public surface: Umbra Setup, the Omarchy theme, the site | operator, 2026-11-15 |
| Hosting and domain | GitHub Pages from the `gh-pages` branch of the public repo `umbra-ui`, at `robert-rocker.github.io/umbra-ui/`; no domain bought | operator, 2026-11-15; repo and address 2026-12-02 ([umbra-ui.md](umbra-ui.md) A2) |
| Stack | Astro + Starlight | §3 |

## 2. Design direction

**The visual reference could not be loaded.** Dribbble answered the automated fetch with an empty page, and the browser extension was not connected. Nothing here is derived from the SUT-RA shot. The direction comes from the brand tokens and the tagline. If you send screenshots of the reference, the textures and type scale are the parts to revisit; the colors would not change, because they come from the color map.

### Tokens

| Group | Tokens | Source |
|---|---|---|
| Color | the fifteen roles of the `umbra` variant (dark theme) and of `lux` (light theme), plus the ANSI slots and the corona gradient | generated: `web/scripts/tokens.mjs` from `brand/tokens/umbra.json` |
| Type | display Chakra Petch 500/700, body IBM Plex Sans 400/600, mono JetBrains Mono 400/700; Latin subsets, self-hosted | `brand/tokens/umbra.json` `font` |
| Space | a 4px base: 4, 8, 12, 16, 24, 32, 48, 72, 112 | `theme.css` |
| Shape | square corners; panels have two cut corners (12px chamfer); inputs 2px | `theme.css`. "Sharp by design" |
| Light | one glow per view, always the accent | brand rule "one light per view" |
| Texture | scanlines (terminal only), a 48px grid (unused by hero A, kept for section backgrounds), grain | `theme.css`; each is one background layer built from a role with `color-mix()` |
| Motion | 150, 320 and 900 ms; one easing curve; `transform` and `opacity` only | `theme.css` |

Proportion follows the brand's 70/20/7/3: backgrounds, surfaces, ultraviolet, other accents. The corona gradient appears once per page, in the hero.

### Hero concepts

| | A · Totality (chosen) | B · Second run |
|---|---|---|
| Idea | the light is behind the disc: a corona ring turns slowly and the disc slides into place on load | the proof is the hero: a terminal replays the install and the run that changes nothing |
| Headline | the tagline | "Run it once. Run it again. Nothing moves." |
| Strength | brand; works the same in lux | product; says the main promise first |
| Weakness | says nothing about what Umbra does until the lead | depends on an illustration until a recorded run exists |
| Screenshot | [hero-a-totality.webp](site-shots/hero-a-totality.webp) | [hero-b-second-run.webp](site-shots/hero-b-second-run.webp) |

B's terminal was kept as the second section of the landing page ("The second run changes nothing").

## 3. Stack: Astro + Starlight

| | Astro + Starlight | VitePress |
|---|---|---|
| Who uses it | — | mise (checked: `docs/.vitepress/` in `jdx/mise`, and its README says "built with VitePress") |
| JavaScript shipped | none by default; the landing page ships two small inline scripts | a Vue app on every page |
| Custom landing page | components in an MDX page, scoped CSS | a Vue component replacing the home layout (what mise does with `HomeHero.vue`) |
| Dark and light | built in, driven by CSS variables, which map one to one onto the roles | built in |
| Search | Pagefind at build time, no service | local search or Algolia |
| Cost | Astro releases move fast: pinned exact versions (`astro` 7.4.12, `@astrojs/starlight` 0.43.1) | — |

Astro wins on the quality bar: no framework runtime to pay for in Lighthouse, and the theme is variables only. It adds Node as a build-time tool for `web/` alone; nothing a user installs depends on it. That is a new dependency under the project's "only when needed" rule, and the reason is the docs: search, navigation and a generated reference are not worth writing by hand.

Borrowed from mise's site: the install command in the hero with a copy control; a "what it manages" grid directly under it; docs grouped by what you are doing (start, concepts, guides, reference); a page for people who want to verify before running (mise's `paranoid.md`, here `guides/verify`); reference pages generated from data files.

## 4. Pages

| Page | Path | Source |
|---|---|---|
| Landing | `/` | `HeroEclipse`, `Landing` |
| Philosophy | `/philosophy/` | `bootstrapper/docs/philosophy.md`, as laid out in the release prompt |
| Getting started | `/start/install/`, `/start/wsl/`, `/start/linux/`, `/start/omarchy/` | bootstrapper README and stack pages |
| Concepts | `/concepts/layers/`, `profiles/`, `exits/`, `palette/` | philosophy, ADR 0011, ADR 0025 |
| Guides | `/guides/omarchy/`, `wsl-work/`, `opting-out/`, `verify/` | stack pages, README "Verify umbra-setup" |
| Reference | `/reference/configuration/` (generated), `/reference/faq/` | `web/scripts/reference.mjs` |
| Project | `/roadmap/`, `/changelog/`, `/contributing/`, `/security/` | written for the site |

## 5. Checks run on 2026-11-15

| Check | Result |
|---|---|
| Build | 21 pages, no errors |
| Links (`web/scripts/links.mjs`) | 976 internal references, 0 problems; also with `SITE_BASE=/umbra-site/` |
| Third-party requests, private repos linked | none |
| Contrast (`web/scripts/contrast.mjs`) | 24 pairings × 2 themes, all pass; lowest text pairing 4.50 (lux accent on surface) |
| Lighthouse 12, mobile, served with gzip | landing 99 / 100 / 100 / 100; install page 99 / 100 / 100 / 100; reference 99 / 100 / 100 / 100 (performance / accessibility / best practices / SEO) |
| Lighthouse 12, desktop | philosophy 100 / 100 / 100 / 100 |
| Phone width (390px) | no horizontal scroll on the landing page or the reference page |
| Screenshots | desktop 1440px and phone 390px, both themes: [home-lux.webp](site-shots/home-lux.webp), [home-umbra-phone.webp](site-shots/home-umbra-phone.webp) |
| Reduced motion | the page renders complete with `prefers-reduced-motion: reduce` (the screenshots above were taken that way) |

Without compression (a plain `python3 -m http.server`) the install page scored 87 on mobile performance; GitHub Pages compresses, so the gzip figures are the ones that apply. Re-run against the live address after publishing (R-18).

## 6. Before publishing

| Item | Why |
|---|---|
| The landing page says each release is installed twice per distro, profile and variant | true only once `matrix.yml` has run green (R-01, R-14). Publish after the RC, not before |
| The terminal is an illustration | replace with a recorded run (R-17) or keep the caption |
| The roadmap page names an uninstall command and pinned vendor installers as "in progress" | keep in step with R-03 and R-05 |
| `/security/` points at GitHub private vulnerability reporting | enable it on `umbra-bootstrapper` first (R-09) |
| The install tabs lead with the quick form | switch to the pinned form when `install.sh` is a release asset (R-04) |
| `site/` and `scripts/site-check.sh` | retire them, and the `site` stage of `verify.sh`, in the same change that publishes `web/` |
| Create `robert-rocker/umbra-ui`, add `SITE_DEPLOY_TOKEN`, enable Pages on `gh-pages` | outside this repo; needs your approval |

## 7. Open

- The visual reference (§2).
- A domain. None suggested or bought; the build takes `SITE_URL` and `SITE_BASE`, so adding one later is a config change.
- French or Spanish pages. Starlight supports locales; not planned for v1.0.
