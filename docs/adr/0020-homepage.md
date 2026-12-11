# 0020 · Homepage: plain static HTML, published in a later stage

- Status: Superseded by [site.md](../plans/site.md) (`web/`) and [0050](0050-universal-cross-os-architecture.md) (legacy `site/` removed in Phase 0)
- Date: 2026-10-29

## Context

The platform run needs a homepage with the one-liner, what Umbra is, the four repos and the Omarchy theme (open decision O1, `docs/plans/homepage.md`). ADR 0014 keeps the homepage in the private root, and P3 keeps the root private until Phase 5; GitHub Pages does not serve a private repo on the free plan. D5 allows dependencies only when needed. The operator chose plain static HTML, the install URL on `main`, and to defer hosting to a documented Stage 9 that publishes through option 1 (a public deploy repo on GitHub Pages) once testing of the published repos is done.

## Decision

- The homepage is hand-written HTML and CSS in the root's `site/`; `themes/generate.py` writes `site/tokens.css` and copies the logo, so colors come only from the brand tokens.
- No site generator, no CDN, no analytics; checks use python3 stdlib (`scripts/site-check.sh`, `verify.sh` stage `site`).
- The one-liner is `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash`, following `main`; `UM_BRANCH=<tag>` selects a fixed version.
- Publishing is Stage 9: only the built `site/` goes to a new public repo on GitHub Pages, after an audit and `approved: publish homepage`. If the root becomes public first, Pages may serve the root's `site/` instead, after the root's own full-history audit.

## Consequences

- No build step: the page is what is committed; the generator keeps tokens and logo in sync.
- Until Stage 9, the page exists only locally; the README and the bootstrapper's README carry the one-liner.
- The private repos appear on the page by name only.

## Revisit when

- The operator wants a custom domain or a short install URL.
- The page grows past one page (docs, blog): reconsider a generator.
- The root becomes public.
