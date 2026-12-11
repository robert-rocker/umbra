// contrast.mjs — WCAG 2 contrast of every color pairing the site uses, in both themes.
// Text needs 4.5:1; large display text and UI marks need 3:1. Neon on black often fails, so each
// pairing is listed here and checked, not assumed. Usage: node scripts/contrast.mjs
import { roles, SITE_THEMES } from './tokens.mjs';

const lum = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

// [foreground role, background role, minimum, where it is used]
const PAIRS = [
  ['fg', 'bg', 4.5, 'body text'],
  ['fg', 'bgDeep', 4.5, 'text on the deep background (hero, terminal)'],
  ['fg', 'surface', 4.5, 'text on panels and code blocks'],
  ['fgMuted', 'bg', 4.5, 'secondary text'],
  ['fgMuted', 'bgDeep', 4.5, 'captions in the hero and terminal'],
  ['fgMuted', 'surface', 4.5, 'secondary text on panels'],
  ['accent', 'bg', 4.5, 'links, eyebrows'],
  ['accent', 'bgDeep', 4.5, 'links in the hero'],
  ['accent', 'surface', 4.5, 'links on panels'],
  ['accent2', 'bg', 4.5, 'emphasis'],
  ['accent2', 'bgDeep', 4.5, 'prompt sign in the terminal'],
  ['accent2', 'surface', 4.5, 'keywords in code'],
  ['info', 'bgDeep', 4.5, 'paths in the terminal'],
  ['info', 'surface', 4.5, 'variables in code'],
  ['ok', 'bgDeep', 4.5, '"0 changed" in the terminal'],
  ['ok', 'surface', 4.5, 'strings in code'],
  ['warn', 'bgDeep', 4.5, 'warnings in the terminal'],
  ['warn', 'surface', 4.5, 'numbers in code'],
  ['link', 'surface', 4.5, 'function names in code'],
  ['error', 'bg', 4.5, 'error text'],
  ['bgDeep', 'accent', 4.5, 'label on the primary button'],
  ['bg', 'accent', 4.5, 'label on the copy button'],
  ['accent', 'bg', 3, 'focus ring and active borders'],
  ['border', 'bg', 1, 'hairlines (decorative, no minimum)'],
];

let failed = 0;
for (const [theme, variant] of Object.entries(SITE_THEMES)) {
  const r = roles(variant);
  console.log(`\n${theme} (${variant})`);
  for (const [fg, bg, min, use] of PAIRS) {
    const value = ratio(r[fg], r[bg]);
    const ok = value >= min;
    if (!ok) failed++;
    console.log(`  ${ok ? 'ok  ' : 'FAIL'} ${value.toFixed(2).padStart(5)} ≥ ${String(min).padEnd(3)} ${fg} on ${bg} — ${use}`);
  }
}
console.log(`\ncontrast: ${failed} failure(s)`);
process.exit(failed ? 1 : 0);
