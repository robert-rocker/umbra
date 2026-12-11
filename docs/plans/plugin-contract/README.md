# Plugin contract v1: draft

C0 draft of [ADR 0047](../../adr/0047-plugin-contract-v1.md). It is input for review, not code. At C2 the schemas move to `internal/plugin/protocol/schema/` and Go types are generated from them (ADR 0048 B6).

| File | What it is |
|---|---|
| [schema/manifest.v1.json](schema/manifest.v1.json) | `plugin.toml`, read as TOML and checked against this schema |
| [schema/messages.v1.json](schema/messages.v1.json) | Every message: `invoke`, `host.call`, `host.result`, `host.denied`, `out`, `result` |
| [examples/hello.plugin.toml](examples/hello.plugin.toml) | The sample third-party plugin (C2) |
| [examples/ai.plugin.toml](examples/ai.plugin.toml) | umbra ai as a first-party plugin, from the capability inventory (`core.md` §10) |
| [examples/session.jsonl](examples/session.jsonl) | One `hello` run on the exec transport, including a denied call |
| [validate.py](validate.py) | Checks that both schemas are valid, that the examples pass, and that 8 bad cases fail (`python3 validate.py`, needs `jsonschema`) |

## Run

1. The core resolves `umbra <plugin> <cmd> …` through the merged registry and parses the flags.
2. It sends `invoke`. Each command runs once, with no terminal: v1 has no interactive plugins (`core.md` §8.16).
3. The plugin makes `host.call`s, one at a time. Each one gets a `host.result` or a `host.denied`.
4. The plugin sends `out` messages for user text, then one `result`. It may include `exec_after`, a declared command the core runs once the plugin has exited.
5. The run ends at the manifest's `timeout_s`, or 600 s at most. If the plugin sends nothing for that long, the run gets exit code 124.

## Operations

| Op | Capability (scope) | Params → value |
|---|---|---|
| `vault.read` | `vault_read` (globs) | `{path}` → text |
| `vault.list` | `vault_read` | `{dir}` → paths |
| `vault.append` | `vault_write` (globs) plus the vault write rules (ADR 0035) | `{path, header, lines}` → null |
| `vault.write` | `vault_write` | `{path, content}` → null, atomic |
| `config.get` / `config.set` | `config` | `{file, key[, value]}` under `~/.config/umbra/<name>/` |
| `data.read` / `data.write` / `data.list` | `data` | `{path[, content]}` under `~/.local/share/umbra/plugins/<name>/` |
| `fs.write` / `fs.remove` | `fs_write` (globs, `~` allowed) or `fs_write_arg` (`{arg, globs}` below a path argument) | `{path, content}` / `{path}` → null; every write and remove updates the install manifest |
| `proc.run` | `proc_spawn` (command names) | `{cmd, args, cwd?, stdin?}` → `{code, stdout, stderr}`; the output is captured and there is no terminal |
| `net.request` | `net` (host:port) | `{method, url, headers?, body?, timeout_ms}` → `{status, body}` |
| `env.get` | `env` (names, `PREFIX*`) | `{name}` → string or null |
| `notify.send` | `notify` | `{title, body, priority: p1|p2|p3}` → null; only P1 interrupts (direction Q10) |

## Install manifest (S1)

The core keeps one install manifest per plugin at `~/.local/share/umbra/plugins/<name>/installed.json`:

```json
{ "contract": 1, "plugin": "ai", "files": [
  { "path": "~/.claude/rules/umbra-core.md", "sha256": "…", "written": "2026-11-07T10:00:00Z", "run_id": "r-01" }
] }
```

- The **core** writes it, not the plugin. Every `fs.write` and `fs.remove` updates it, so the manifest is complete for third-party plugins too.
- `umbra <name> uninstall`, and `umbra plugin rm`, remove exactly the listed files. A file whose sha256 no longer matches was changed by the user: the core keeps it and prints its path.
- `doctor` reports listed files that are missing and changed files.
- The trust record of a third-party binary (its sha256, ADR 0047) lives in the same folder.

## What writing the umbra ai manifest found

| # | Finding | Proposed handling | Where |
|---|---|---|---|
| G1 | `setup` and `profile edit` ask questions in the terminal | The questions move to `internal/tui` wizards that fill the flags. The plugin stays non-interactive | C5; the registry wizard field (ADR 0031) |
| G2 | `init REPO` writes into a folder the user picks | New `fs_write_arg`: globs below a path argument | schema, ADR 0047 |
| G3 | `profile run` execs the agent | New `exec_after` in `result`, limited to declared commands. The plugin never holds the terminal | schema, ADR 0047 |
| G4 | Config is split across `ai.toml` and `profiles.toml` | `config` is a folder per plugin. C5 moves both files to `~/.config/umbra/ai/` with a one-time migration | C5 |
| G5 | `git config --global` changes `~/.gitconfig` through a spawned process | A spawned process is not confined. `proc_spawn` is shown at install as "may run git", and doctor does not try to audit what it does | ADR 0047 trust text |
| G6 | The MCP context server runs for a long time | `services` lists it; the agent starts it (S2) | schema |
