// reference.mjs — writes src/content/docs/reference/configuration.mdx from Umbra v2's
// declarative manifests (ADR 0050), so the reference page never drifts from the code.
// Usage: node scripts/reference.mjs [--check]
import { readFileSync, writeFileSync, existsSync, mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const M = root + '../manifests/';
const readJSON = (p) => JSON.parse(readFileSync(M + p, 'utf8'));

const personal = readJSON('modes/personal.json');
const work = readJSON('modes/work.json');
const tools = readJSON('tools.json').tools;
const configs = readJSON('configs.json').configs;

const cliCommands = [
  ['`umbra setup`', '`--manifest`, `--mode`, `--theme`, `--prompt`, `--resume`, `--dry-run`, `--until`, `--json`, `--events`, `--password-stdin`, `--secrets-stdin`', 'Run the setup manifest in ten stages (user, shell, tools, configs, AI tools, agents, logins, report). With a terminal and no manifest it opens `umbra-tui`, which asks the questions first.'],
  ['`umbra plan`', '`--mode`, `--theme`, `--components`, `--skip`, `--skip-tools`, `--json`', 'Compute the deterministic reconciliation plan without changing disk.'],
  ['`umbra diff`', '`--theme`, `--source-dir`, `--json`', 'Compare desired `config/` files against disk and the SHA-256 ledger.'],
  ['`umbra apply`', '`--mode`, `--theme`, `--dry-run`, `--force`, `--skip-packages`, `--skip-tools`, `--symlink`, `--json`', 'Execute native OS packages, `mise` tools, config deployments, and OS hooks.'],
  ['`umbra mode`', '`--json`', 'Print this environment\'s Mode; exit 1 when it has none.'],
  ['`umbra mode set`', '`personal\|work`, `--dry-run`, `--yes`, `--theme`, `--force`, `--skip-packages`, `--skip-tools`, `--json`', 'Show what a Mode change installs, writes, removes and leaves installed, then apply it after confirmation.'],
  ['`umbra uninstall`', '`--state-dir`, `--json`', 'Remove all Umbra-managed files, restore original backups, and forget the Mode.'],
  ['`umbra doctor`', '`--skip-tools`, `--json`', 'Inspect platform, package manager, `git`, `mise`, and work-mode policy compliance.'],
  ['`umbra theme`', '`set <variant>`, `build`, `check`, `contrast`, `drift`, `validate`, `verify`', 'Switch the active palette live (`umbra`, `void`, or `lux`) or compile `brand/tokens/umbra.json` and enforce WCAG AA contrast and zero color drift.'],
  ['`umbra prompt`', '`list`, `set <style>`, `--json`', 'List or switch Starship prompt layouts (`eclipse`, `zen`, `capsule`, `orbit`) across all three color palettes without re-running setup.'],
  ['`umbra cheat`', '`[query]`, `--online`, `--insert`, `--category`, `--theme`, `--json`', 'Open the centered Spotlight cheatsheet modal offline (curated catalog, `mise` tools, custom Markdown, local `tealdeer`). Press `Ctrl+O` or pass `--online` for `cheat.sh`.'],
  ['`umbra tool`', '`list`, `info <id>`, `add <id...>`, `remove <id...>`, `--dry-run`, `--json`', 'Inspect, add, or remove universal `mise` tools in `manifest.json` with Mode policy enforcement and cache refresh.'],
  ['`umbra update`', '`--self`, `--tools`, `--latest`, `--check`, `--dry-run`, `--json`', 'Update Umbra binaries (SHA-256 verified), `mise` tools (`--locked` by default, `--latest` floating), pinned Fish/Zsh plugins, and `tealdeer` pages.'],
  ['`umbra clean`', '`--cache`, `--dry-run`, `--json`', 'Prune unused `mise` installs, keep the 5 newest setup logs, remove unreferenced backup files, and optionally clear caches.'],
  ['`umbra-tui`', '`setup`, `spotlight`, `--dry-run`, `--skip-packages`, `--skip-tools`', 'Bubble Tea v2 frontend (isolated in `tui/`). `umbra setup` opens the wizard; `umbra cheat` opens the Spotlight modal.'],
];

const commandTable = [
  '| Command | Key flags | What it does |',
  '|---|---|---|',
  ...cliCommands.map(([c, f, d]) => `| ${c} | ${f} | ${d} |`),
].join('\n');

const modeTable = [
  '| Mode | Default components | Personal accounts | External MCP |',
  '|---|---|---|---|',
  `| \`${personal.name}\` | ${personal.default_components.map((c) => '`' + c + '`').join(', ')} | ${personal.allow_personal_accounts ? 'allowed' : 'blocked'} | ${personal.allow_external_mcp ? 'allowed' : 'blocked'} |`,
  `| \`${work.name}\` | ${work.default_components.map((c) => '`' + c + '`').join(', ')} | ${work.allow_personal_accounts ? 'allowed' : 'blocked'} | ${work.allow_external_mcp ? 'allowed' : 'blocked'} |`,
].join('\n');

const toolTable = [
  '| Tool | Component | `mise` package | Work-safe | Description |',
  '|---|---|---|---|---|',
  ...tools.map((t) => `| \`${t.id}\` | \`${t.component}\` | \`${t.mise_pkg}\` | ${t.work_safe ? 'yes' : 'no (personal only)'} | ${t.description} |`),
].join('\n');

const configTable = [
  '| Config | Component | Source | Description |',
  '|---|---|---|---|',
  ...configs.map((c) => `| \`${c.id}\` | \`${c.component}\` | \`${c.source}\` | ${c.description} |`),
].join('\n');

const page = `---
title: CLI, Modes, and manifests
description: Every command, flag, Mode, universal mise tool, and plain config in Umbra v2, generated from manifests/.
---

{/* Generated by web/scripts/reference.mjs from manifests/ — do not edit by hand. */}

Umbra v2 (ADR 0050) ships a zero-dependency cross-OS Go binary (\`umbra\`) for Linux (Native & WSL), macOS, and Windows PowerShell, with an optional Bubble Tea v2 frontend (\`umbra-tui\`) isolated in \`tui/\`.

## Commands

${commandTable}

## Modes

One Mode per environment (ADR 0055). The first \`umbra apply --mode personal|work\` records it; later commands use it, and refuse another; only \`umbra mode set\` changes it, after showing what changes.

${modeTable}

## The setup manifest

\`umbra setup\` reads \`~/.config/umbra/manifest.json\` (Windows: \`%APPDATA%\\umbra\`), which \`umbra-tui\` writes. It is version 3, and version 1 and 2 files still load. Loading is strict: an unknown field is an error naming the file. It never holds the Mode, a password or a token.

| Field | Meaning |
|---|---|
| \`version\` | \`3\` |
| \`theme\`, \`prompt\`, \`lang\` | \`umbra\`, \`void\` or \`lux\`; \`eclipse\`, \`zen\`, \`capsule\` or \`orbit\`; an optional language code |
| \`profile\` | \`minimal\`, \`default\` or \`full\`: each includes the one before |
| \`tools\` | \`{"add":[…],"remove":[…]}\`: tool ids to add to or remove from the profile |
| \`user\` | \`{"name":…,"create":true}\`: the person the run is for; absent means whoever runs it |
| \`shell\` | \`{"name":"fish"\\|"zsh"\\|"bash","make_default":true}\`: fish by default, bash is kept when declined |
| \`ai\` | \`{"tools":[…],"md_sources":[{"source":…,"agent":"claude"\\|"opencode"}]}\`: the AI CLIs to install, and your own instruction files to merge; a source is a path, an \`https://\` URL, \`gist:<id>\` or \`repo:<owner>/<repo>/<path>\` |
| \`agents\` | \`{"orchestrator":true}\`: set up the Orchestrator to its install level; with \`"later":true\`, only install its files and report the commands that sync and configure it |
| \`logins\` | the logins to walk through at the end (\`gh\`, \`claude\`, \`copilot\`, …) |

Each \`md_sources\` file is merged into its agent's file (\`~/.claude/CLAUDE.md\` for claude, \`~/.config/opencode/AGENTS.md\` for opencode) as a marked block, and what you wrote around the blocks is kept. Removing a source from \`md_sources\`, or moving it to another path or agent, does not remove its old block: delete that block from \`CLAUDE.md\` or \`AGENTS.md\` by hand.

The stages run in this order: detect, user, base, shell, tools, config, ai, agents, logins, report. A failed user, base or shell stage stops the run; a failed tool, config, AI tool or agent is reported at the end, and \`umbra setup --resume\` continues from the first unfinished stage. Re-running with a tool or config unticked uninstalls the tool and restores the config's backup.

## Universal CLI & dev tools (\`mise\`)

Managed identically across Linux, WSL, macOS, and Windows via \`manifests/mise.toml\`. Pass \`--skip-tools\` to opt out.

${toolTable}

## Plain shared configs (\`config/\`)

Deployed with a SHA-256 state ledger, automatic backups, Windows symlink-to-copy fallback, and clean \`umbra uninstall\`.

${configTable}
`;

const target = root + 'src/content/docs/reference/configuration.mdx';
if (process.argv.includes('--check')) {
  if (!existsSync(target) || readFileSync(target, 'utf8') !== page) {
    console.error('reference: stale, run `npm run gen`');
    process.exit(1);
  }
  console.log('reference: current');
} else {
  mkdirSync(root + 'src/content/docs/reference', { recursive: true });
  writeFileSync(target, page);
  console.log('reference: wrote reference/configuration.mdx');
}
