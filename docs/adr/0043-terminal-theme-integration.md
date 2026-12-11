# 0043 · The terminal follows the theme: Windows Terminal fragment, PowerShell prompt

- Status: Accepted (G-B1, "approved: G-B1", 2026-11-06); amended by [0044](0044-packages-shell-make-default.md) and [0065](0065-windows-flow-c.md) (decision 5: `umbra.exe` now writes the fragment and the font)
- Date: 2026-11-06
- Relates to: [0042](0042-windows-entry-point.md), `docs/plans/setup-integration.md` part B, direction M1

## Context

umbra-setup paints its own background (0.3.2). The terminal around it does not, and neither does the shell after the install. On a light Windows Terminal scheme, void's prompt and tools are hard to read. Q9 asks for Windows Terminal and PowerShell to be customized too, "at least with the same prompt".

## Facts checked (2026-11-06)

| Fact | Source |
|---|---|
| Per-user fragments: `C:\Users\<user>\AppData\Local\Microsoft\Windows Terminal\Fragments\{app-name}\{file-name}.json`; the terminal reads every `.json` there | learn.microsoft.com/windows/terminal/json-fragment-extensions (updated 2025-11-12) |
| A fragment may add `schemes` (with `name` and all 16 colors, `black` through `brightWhite`) and `profiles` (new ones need `name`) | same page; color-schemes page (updated 2025-08-21) |
| `updates` with a GUID may modify only Command Prompt, PowerShell and dynamic profiles. The page's example is the WSL-generated "Ubuntu" profile, GUID = UUIDv5(`{2bde4a90-d05f-401c-9492-e40884ead1d8}`, name as UTF-16LE) | same page |
| `font.face` in a fragment profile is not documented on that page | same page (`verify` at G-B3) |
| Starship in PowerShell: `Invoke-Expression (&starship init powershell)` at the end of `$PROFILE`; install with `winget install --id Starship.Starship` | starship.rs/guide |
| Windows PowerShell 5.1 here has execution policy `Restricted` (no `$PROFILE`); PowerShell 7.6.9 has `RemoteSigned`; `winget` and `wt` are present | this machine |

## Decision

1. **One generator.** `internal/theme` tokens generate the Windows Terminal schemes "Umbra Void", "Umbra" and "Umbra Lux". The 16 slots follow ux-spec §5.2. Each scheme is a generated, golden-tested JSON. Ghostty and Termux are later targets of the same generator (best effort, Q8).
2. **Own profile, not an update.** The fragment `Fragments\Umbra\umbra.json` adds the schemes and an "Umbra · <distro>" profile:
   - `commandline`: `wsl.exe -d <distro> --cd ~`;
   - `colorScheme`: the chosen variant;
   - the brand font (JetBrains Mono Nerd Font).

   The user's existing profiles are never touched, and removing the folder undoes everything. Updating the WSL-generated profile through `updates` is documented and possible, but it changes something the user owns, so it is not the default.
3. **Font.** Windows Terminal needs the Nerd Font installed in Windows. It is installed per user, which needs no admin; the exact registry and folder steps are `verify` at G-B2. If the font cannot be installed, the profile falls back to `Cascadia Mono` and says so.
4. **PowerShell prompt (opt-in):**
   - starship through `winget`, the same `starship.toml` as WSL, and one marked block appended to `$PROFILE`.
   - In PowerShell 7 (`RemoteSigned`) that is enough.
   - In Windows PowerShell 5.1 under `Restricted`, the profile does not load. Umbra **does not change the policy**. It says so and offers the command (`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`) for the user to run.
5. **Where it runs.** `install.ps1` writes the Windows side (fragment, font, PowerShell) after stage 2, when the user chose the theme component. From inside WSL without the driver, stage 2 writes only the fragment, through `cmd.exe /c echo %LOCALAPPDATA%` and `wslpath`.
6. **Detect light and dark.** At boot, umbra-setup asks the terminal for its background (OSC 11; the Bubble Tea v2 API is `verify`). On a light background, the theme screen preselects `lux` and says why. `UM_THEME` wins.
7. **Doctor and uninstall.** The doctor checks that the fragment exists and names an existing scheme. Uninstall removes the fragment folder and the marked `$PROFILE` block.

## Consequences

- New Windows-side writes, all per user, none needing admin, each removable.
- A golden test for the generated JSON. A Pester test for the `$PROFILE` block: idempotent, and removed cleanly.
- No silent change to security settings.

## Revisit when

- Windows Terminal documents `font` for fragments, or stops loading fragments.
- PowerShell 5.1 is dropped.

## Implementation

- The scheme generator already existed: `themes/generate.py` writes `themes/terminals/windows-terminal/*.json` and the Go tokens, and its drift check keeps them in step.
- Bootstrapper `d5fc33c`: `theme.Fragment(distro, variant, font)` builds the schemes from the Go tokens and the "Umbra · <distro>" profile. A test checks each scheme against the generated files, and a golden pins the fragment (`internal/theme/testdata/wt-fragment.json`). G-B1 is met.
- The font face `JetBrainsMono Nerd Font` is `verify` at G-B3.

### G-B2 (2026-11-06)

- **Components.** There was no theme component. Operator's answer, "Two rows (Recommended)": `terminal` (WSL, on by default: fragment and font) and `pwsh` (WSL, off by default: the prompt). A stored selection from before keeps both off on a re-run.
- **Where it runs** (refines decision 5): every Windows-side write is done from inside WSL by `env/wsl/install/terminal.sh`, as stage 2's phases `run_onchange_after_50-terminal.sh` and `…51-pwsh.sh`. `install.ps1` adds nothing: its stage 2 runs the same phases, so both entry points behave the same.
- **Fragment.** `umbra-setup --wt-fragment <variant> --wt-font <face>` prints it (`theme.Fragment`, distro from `WSL_DISTRO_NAME`); terminal.sh writes it to `%LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\Umbra\umbra.json`. Without umbra-setup (a `--yes` run), it warns and skips.
- **Font.** The release `desktop` already pins (nerd-fonts v3.5.1 `JetBrainsMono.tar.xz`, sha256 in `checksums.sha256`, matched on 2026-11-06), four styles copied to `%LOCALAPPDATA%\Microsoft\Windows\Fonts` and each registered under `HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts` as `<name> (TrueType)` = full path. Source: the blogs found disagree in details, so the format was read from this machine's existing per-user fonts (`reg.exe query`, e.g. `FiraCode-Bold (TrueType) REG_SZ C:\Users\…\AppData\Local\Microsoft\Windows\Fonts\FiraCode-Bold.ttf`). If the font fails, the profile uses `Cascadia Mono` and says so.
- **Prompt.** `winget install --id Starship.Starship --exact --source winget` (flags from `winget install --help` on this machine) unless `starship.exe` is already found. Starship does not document a Windows default path, so the block sets `STARSHIP_CONFIG` to `%LOCALAPPDATA%\umbra\starship.toml`, a file of Umbra's own; the user's own `starship.toml` is never touched. The block is written in the profile's own line ending and runs only when `starship` is found. `Get-ExecutionPolicy` is read; under `Restricted` or `AllSigned` the user is told and given `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` to run.
- **Doctor.** `13_terminal.sh`: the fragment exists and its profile names a scheme it defines. `14_pwsh.sh`: Umbra's starship.toml exists. Both warn and pass when interop is off.
- **Remove.** `terminal.sh --remove` (fragment folder, four font files, four registry values) and `--pwsh-remove` (the blocks byte for byte, Umbra's starship.toml; starship itself stays, with the winget command named).

### G-B3 (2026-11-06, partial)

A real install for the operator's Windows user (`terminal.sh --run`, theme void), on Windows Terminal 1.24.12741.0. Screenshots in `docs/setup-tui/evidence/g-b3/`, made with `scripts/wt-capture/` (one new WT window at a time, captured with `PrintWindow`, then closed):

| # | What | Result |
|---|---|---|
| 01 | the "Umbra · Rocker-Arch" profile as is | the profile loads (tab title), but its background is `#1A1B26`: the user's `profiles.defaults` (`colorScheme: tokyonight`, `font: FiraCode Nerd Font`) outranks the fragment's `colorScheme` and `font` |
| 02, 03 | the same profile with `--colorScheme "Umbra Void"` / `"Umbra Lux"` | the generated schemes are registered and exact: `#07060D`, `#F7F5FE`; Nerd Font glyphs, bold and italic render |
| 04, 05 | umbra-setup in void on One Half Light, and on the user's dark scheme | every cell `#07060D` on both: the 0.3.2 painted background holds on a light scheme |
| 06, 07 | lux on One Half Light; umbra in the Umbra profile | `#F7F5FE`; `#0E0B1A` |

Findings:
- **`profiles.defaults` wins over a fragment profile** (seen above; the fragment, dynamic-profile and profile pages do not state the order). On a machine without defaults the fragment's scheme applies. **Decided 2026-11-06, operator: "Tell the user only".** Umbra never writes `settings.json`. After the fragment, `terminal.sh` reads `profiles.defaults` in each settings.json it finds (stable, Preview, unpackaged); when it sets `colorScheme` or a font, it names them and says where to pick the Umbra scheme and font for the Umbra profile (bootstrapper `defaults_hint`, 4 cases in `unit_terminal.sh`; on this machine it named `tokyonight` and `FiraCode Nerd Font`, and settings.json kept its sha256).
- **WT writes a stub** for the profile into `settings.json` (`guid`, `name`, `source: "Umbra"`, `hidden: false`) when it loads the fragment. It is Windows Terminal's write, not Umbra's. What happens to it after `--remove`: not checked yet.
- **A running Windows Terminal** loads a new fragment only on a settings reload or restart; the message now says so.
- **Font names:** the GDI family (name ID 1) is `JetBrainsMono NF`; the typographic family (ID 16) and the system font list (WPF `SystemFontFamilies`) say `JetBrainsMono Nerd Font`, the face the fragment uses. That WT renders the profile with it is not seen here, because the defaults' font wins.
- **Lux bold** renders pale in WT (bold default text as a bright color, WT's default `intenseTextStyle`). Not changed here; a follow-up for the lux scheme.

## Gates

- **G-B1:** this ADR approved ("approved: G-B1"); generator plus golden schemes.
- **G-B2:** fragment, font and `$PROFILE` block, written and removed, tested against a fake `%LOCALAPPDATA%` and a fake `$PROFILE`. ✔ 2026-11-06 (above).
- **G-B3:** real Windows Terminal on a light and a dark default scheme, with screenshots. Partial 2026-11-06 (above): the `profiles.defaults` decision is made ("Tell the user only"); still open: the profile's own font rendered by WT, the stub after `--remove`, the pwsh prompt.
- **G-B4:** light and dark detection: a unit test, plus a pty test with a fake OSC 11 reply.

## Amendment (2026-11-06, ADR 0044, operator: "Mend ADR. User gets prompted to confirm default profile")

Umbra writes one thing in `settings.json`, the top-level `defaultProfile`, and only after the user confirms it on Make default:

- It is set to PowerShell 7's profile guid, read from the file.
- A backup comes first.
- Everything else in this ADR stands, including "Tell the user only" for `profiles.defaults`.
