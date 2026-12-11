// The Umbra site (docs/plans/site.md). Static output, no trackers, self-hosted fonts.
// SITE_URL and SITE_BASE come from the deploy job; the defaults suit `npm run dev`.
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import { readFileSync } from 'node:fs';

// Astro writes a redirect's destination as given, so it carries the base path itself.
const base = process.env.SITE_BASE ?? '/';
const codeThemes = JSON.parse(readFileSync(new URL('./src/styles/code-themes.json', import.meta.url), 'utf8'));

export default defineConfig({
  site: process.env.SITE_URL ?? 'http://localhost:4321',
  base,
  trailingSlash: 'always',
  redirects: { '/concepts/profiles/': `${base.replace(/\/$/, '')}/concepts/modes/` },
  integrations: [
    starlight({
      title: 'Umbra',
      description: 'Dark by default. Sharp by design. One command sets up your shell, prompt, editor and tools on Linux, with one palette everywhere.',
      logo: { src: './src/assets/eclipse.svg', alt: '' },
      favicon: '/favicon.svg',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/robert-rocker/umbra' }],
      customCss: [
        '@fontsource/chakra-petch/latin-500.css',
        '@fontsource/chakra-petch/latin-700.css',
        '@fontsource/ibm-plex-sans/latin-400.css',
        '@fontsource/ibm-plex-sans/latin-600.css',
        '@fontsource/jetbrains-mono/latin-400.css',
        '@fontsource/jetbrains-mono/latin-700.css',
        './src/styles/tokens.css',
        './src/styles/theme.css',
      ],
      expressiveCode: { themes: codeThemes, useStarlightUiThemeColors: true },
      pagefind: true,
      lastUpdated: false,
      credits: false,
      sidebar: [
        { label: 'Philosophy', link: '/philosophy/' },
        {
          label: 'Getting started',
          items: [
            { label: 'Install', link: '/start/install/' },
            { label: 'WSL', link: '/start/wsl/' },
            { label: 'Ubuntu and Arch', link: '/start/linux/' },
            { label: 'Omarchy', link: '/start/omarchy/' },
          ],
        },
        {
          label: 'Concepts',
          items: [
            { label: 'Layers', link: '/concepts/layers/' },
            { label: 'Modes', link: '/concepts/modes/' },
            { label: 'Exits', link: '/concepts/exits/' },
            { label: 'One palette', link: '/concepts/palette/' },
          ],
        },
        {
          label: 'Guides',
          items: [
            { label: 'Umbra on Omarchy', link: '/guides/omarchy/' },
            { label: 'A work-only WSL', link: '/guides/wsl-work/' },
            { label: 'Opting out of everything', link: '/guides/opting-out/' },
            { label: 'Verify what you run', link: '/guides/verify/' },
          ],
        },
        {
          label: 'Reference',
          items: [
            { label: 'Flags and variables', link: '/reference/configuration/' },
            { label: 'FAQ', link: '/reference/faq/' },
          ],
        },
        {
          label: 'Project',
          items: [
            { label: 'Roadmap', link: '/roadmap/' },
            { label: 'Changelog', link: '/changelog/' },
            { label: 'Contributing', link: '/contributing/' },
            { label: 'Security', link: '/security/' },
          ],
        },
      ],
    }),
  ],
});
