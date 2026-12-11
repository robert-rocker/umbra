// links.mjs — checks the built site (dist/): every internal href and src resolves to a file, every
// in-page anchor exists, no private repo is linked, and no page asks a third party for anything.
// Usage: node scripts/links.mjs   (after `npm run build`)
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const base = (process.env.SITE_BASE ?? '/').replace(/\/$/, '');
const pages = [];
(function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p);
    else if (name.endsWith('.html')) pages.push(p);
  }
})(dist);

// Only these repositories are public; a link to any other robert-rocker repository is refused.
const PUBLIC = new Set(['umbra', 'umbra-bootstrapper', 'omarchy-umbra-theme']);
const linksPrivate = (html) =>
  [...html.matchAll(/github\.com\/robert-rocker\/([A-Za-z0-9._-]+)/g)].some((m) => !PUBLIC.has(m[1].replace(/\.git$/, '')));
const ids = new Map();
const idsOf = (file) => {
  if (!ids.has(file)) ids.set(file, new Set([...readFileSync(file, 'utf8').matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])));
  return ids.get(file);
};
const errors = [];
let checked = 0;
for (const page of pages) {
  const html = readFileSync(page, 'utf8');
  const rel = page.slice(dist.length);
  if (linksPrivate(html)) errors.push(`${rel}: links a private repo`);
  // Third-party requests: anything the browser would fetch on load from another origin.
  for (const m of html.matchAll(/<(?:script|img|iframe|source|video|audio)\b[^>]*\ssrc="(https?:)?\/\/([^"]+)"/g)) errors.push(`${rel}: third-party request to ${m[2]}`);
  for (const m of html.matchAll(/<link\b[^>]*\shref="(https?:)?\/\/([^"]+)"[^>]*>/g)) {
    if (!/rel="(?:canonical|alternate|sitemap|me)"/.test(m[0])) errors.push(`${rel}: third-party request to ${m[2]}`);
  }
  for (const m of html.matchAll(/\s(?:href|src)="([^"]+)"/g)) {
    const ref = m[1].replace(/&amp;/g, '&');
    if (/^(?:https?:|mailto:|data:|#$)/.test(ref) || ref.startsWith('//')) continue;
    checked++;
    const [pathPart, hash] = ref.split('#');
    let target;
    if (pathPart === '') target = page;
    else {
      let abs = pathPart.startsWith('/') ? join(dist, pathPart.slice(base.length)) : join(dirname(page), pathPart);
      abs = abs.split('?')[0];
      target = existsSync(abs) && statSync(abs).isDirectory() ? join(abs, 'index.html') : abs;
      if (pathPart.startsWith('/') && base && !pathPart.startsWith(base + '/')) errors.push(`${rel}: ${ref} ignores the base path`);
    }
    if (!existsSync(target)) errors.push(`${rel}: missing ${ref}`);
    else if (hash && target.endsWith('.html') && !idsOf(target).has(decodeURIComponent(hash))) errors.push(`${rel}: no #${hash} in ${ref}`);
  }
}
for (const e of [...new Set(errors)]) console.log(e);
console.log(`links: ${pages.length} pages, ${checked} internal references, ${new Set(errors).size} problem(s)`);
process.exit(errors.length ? 1 : 0);
