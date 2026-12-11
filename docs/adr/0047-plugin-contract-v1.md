# 0047 · Plugin contract v1

- Status: Accepted (approved: C0, 2026-11-07: "Aprobado!")
- Superseded: 2026-11-30 by the [refocus plan](../../ai/docs/plans/refocus.md). The plugin contract is cut; its drafts are at tag `hub-poc-final`.
- Date: 2026-11-07
- Relates to: [0031](0031-command-registry.md), [0033](0033-cli-languages.md), [0046](0046-core-language-go-for-v1.md), [0007](0007-work-mode-ai-tools.md)

## Context

The operator's answers that shape the contract (`core.md` §8):

- Mechanism: executables plus a manifest, D2.
- Third-party plugins need `--trust`, D5.
- Native binaries, not WASM, §8.7.
- Long-running services stay outside the contract, S2.
- Every plugin uses the contract, S3.
- Messages are defined with JSON Schema, S4.
- First-party plugins are compiled in, §8.11.
- Capabilities are declared and audited, §8.14.

The capability inventory (`core.md` §10) found that umbra ai mostly spawns agents and writes their config. It also does a few localhost HTTP calls.

## Decision

### One interface, two transports

- `internal/plugin` defines `Plugin`: `Describe() Manifest`, then `Invoke(ctx, Request, Host) Result`.
- First-party plugins (`internal/plugins/*`) implement it in process.
- Third-party plugins are executables `umbra-<name>`. The `exec` transport adapts them to the same interface.
- Core code never knows which transport a plugin uses.

### Manifest (`plugin.toml`, schema `manifest.v1.json`)

- `contract = 1`, `name`, `version`, `summary` (an i18n key, or text in each language).
- `commands`: registry entries with the same fields as `commands.json` (ADR 0031). They merge under `umbra <name> …` and show up in help, completion and the shell. A command name that collides with a core command or another plugin is refused at install.
- `capabilities` lists what the plugin may ask the host for. Each capability has a scope:
  - `vault.read` and `vault.write`, with path globs;
  - `config` (a folder per plugin, `~/.config/umbra/<name>/`);
  - `data` (`~/.local/share/umbra/plugins/<name>/`);
  - `proc.spawn`, with command names;
  - `net`, with hosts;
  - `env`, with variable names;
  - `fs.write`, with path globs outside the vault (needed for agent config), and `fs_write_arg`, with globs below a path the user passed as an argument (`umbra ai init REPO`);
  - `exec_after`, with command names the core may exec once the plugin has exited (`umbra ai profile run` launches the agent);
  - `notify`.
- `modes`: the modes the plugin runs in. Work mode runs only first-party plugins, whatever the manifest says (ADR 0007 rules cannot be overridden).

### Messages (schemas in `internal/plugin/protocol/schema/`, Go types generated)

- Core → plugin: `invoke` carries the command path, parsed flags and positionals (the registry parse), `lang`, `mode`, `today`, `device`, and a `run_id`.
- Plugin → core:
  - `host.call` names a capability and an operation, for example `vault.read{path}`, `proc.spawn{cmd,args}` or `net.get{url}`. The core answers with `host.result`, or with `host.denied` when the capability was not declared or does not cover the scope;
  - `out` and `err` carry user-facing text, which the core prints. This keeps TTY, theme and pipes in one place;
  - `result` carries the exit code and, optionally, an `exec_after` command.
- `exec` transport: JSON lines. The protocol uses stdin and stdout; stderr is passed through as diagnostics. One process per invoke. Timeouts come from the manifest, capped by the core.

### Trust and audit

- `umbra plugin add <path|url>` shows the manifest's capabilities. Third-party plugins need `--trust`, and the trust record stores the binary's sha256. If the hash changes, the plugin must be trusted again.
- Capability checks hold for in-process plugins and for host calls. An `exec` plugin is a native process, so it could bypass the host. v1 does not sandbox it: `doctor` flags plugins whose binaries reach outside their declared scope, as far as it can observe, and the manifest's declaration is the agreement. Real isolation (Landlock) comes after v1.

### Outside the contract

- Long-running services, such as an MCP server: a plugin may ship one, and the agent starts it. `doctor` only lists it.

Draft schemas, examples and the findings from writing umbra ai's manifest: `docs/plans/plugin-contract/` in `umbra-ai` at tag `hub-poc-final`.

## Consequences

- umbra ai uses the contract from day one as an in-process plugin. Any capability it cannot declare is a contract gap, found before v1 freezes the contract.
- The registry gains a plugin source. The parity test (ADR 0031) also covers merged plugin commands.
- `contract = 1` is frozen at v1.0.0. Additive fields are allowed afterwards; anything else needs `contract = 2`.

## Answered (2026-11-07)

1. Interactive plugins: "V1 no tiene plugins interactivos". There is no `tty` capability in contract v1; no plugin gets the terminal.
2. S1: "me refería a copiarlos y tener una lista manifest para que uninstall pueda borrar de forma precisa". umbra ai copies agent config (under `fs.write`) and records each file in an install manifest; uninstall removes exactly those files and keeps any the user changed.

## Options that were offered

1. **Interactive plugins.** Under the `tty` capability, the core suspends its TUI and gives the terminal to the plugin process, and the protocol moves to fd 3/4 (`verify` portability). The alternative is no interactive third-party plugins in v1. Recommended: no interactive third-party plugins in v1; first-party plugins use `internal/tui`.
2. **S1, agent config install.** umbra ai can copy files and record a manifest of what it wrote (`fs.write`), or keep symlinks, which needs one more operation. Recommended: copy plus a manifest of written files.

## Revisit when

- A plugin needs streaming output or a long-running service inside the core.
- Isolation is required before v1, for example by a third-party plugin people actually use.
