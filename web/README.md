# web

The Umbra website: landing, philosophy, docs, roadmap. Plan and design direction: [docs/plans/site.md](../docs/plans/site.md).

- **Stack:** [Astro](https://astro.build) with [Starlight](https://starlight.astro.build). Static output, search built at build time (Pagefind), no analytics, no cookies, no third-party request. Fonts are self-hosted from `@fontsource`.
- **Colors:** only from `brand/tokens/umbra.json`. `scripts/tokens.mjs` writes `src/styles/tokens.css` and the code-block themes. The site's dark theme is the `umbra` variant and its light theme is `lux`.
- **Reference page:** `scripts/reference.mjs` writes `src/content/docs/reference/configuration.mdx` from the installer's argument parsers, `components.tsv` and the stack README.

```sh
npm ci
npm run dev              # http://localhost:4321
npm run check            # generated files current; contrast of every pairing, both themes
npm run build            # dist/
node scripts/links.mjs   # links, anchors, no private repo, no third-party request
```

| Path | What |
|---|---|
| `src/content/docs/` | the pages (Markdown and MDX) |
| `src/components/` | `HeroEclipse`, `Install`, `Terminal`, `Landing` |
| `src/styles/theme.css` | spacing, shape, texture and motion tokens; Starlight's variables mapped to the roles |
| `src/styles/tokens.css`, `src/styles/code-themes.json`, `src/content/docs/reference/configuration.mdx` | generated; do not edit |
| `scripts/` | `tokens.mjs`, `contrast.mjs`, `reference.mjs`, `links.mjs` |

Publishing: `.github/workflows/site.yml`, started by hand from `main` with `publish=true`; it deploys to umbra's own GitHub Pages at https://robert-rocker.github.io/umbra/ (Pages source: GitHub Actions). `SITE_URL` and `SITE_BASE` set the address.

Rules for changes:

- Motion uses `transform` and `opacity` only, and has a `prefers-reduced-motion` branch.
- A new color pairing gets a row in `scripts/contrast.mjs`.
- The terminal on the home page says it is an illustration until a recorded run replaces it.
