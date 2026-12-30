# Operator runbook

A refresher for the steps only the operator runs: publishing the site, the Omarchy mirror, the first run on the work machine, and (until it is done) going public. Settings in GitHub are the person's: this page says what to click, and the assistant does none of it.

## 1. The site (`.github/workflows/site.yml`)

**What runs by itself.** Pull requests and pushes to `main` that touch `web/`, `brand/tokens/`, `manifests/` or the workflow build the site and check it. Nothing is published.

**Before pushing**, run the same checks locally, with the base the site is served under:

```sh
cd web && npm ci
npm run gen                     # after any change to manifests/ or brand/tokens/
npm run check                   # generated files current, contrast
SITE_BASE=/umbra/ npm run build && SITE_BASE=/umbra/ node scripts/links.mjs
```

**Publishing** deploys the built site to this repository's own GitHub Pages, at <https://robert-rocker.github.io/umbra/>. It needs no token.

1. Once: Settings, Pages, Source **GitHub Actions**.
2. Actions, **site**, *Run workflow*, branch `main`, tick **publish**. Or:
   ```sh
   gh workflow run site.yml --ref main -f publish=true
   gh run watch "$(gh run list --workflow site.yml --limit 1 --json databaseId -q '.[0].databaseId')"
   ```
3. Open the site and one redirected page (`/umbra/concepts/profiles/` lands on Modes).

| Failure | Fix |
|---|---|
| `reference: stale, run npm run gen` | `cd web && npm run gen`, commit `web/src/content/docs/reference/` |
| `links: … ignores the base path` | a link or redirect without `/umbra/`: in content use relative links; `astro.config.mjs` builds redirect destinations from `SITE_BASE` |
| the deploy job is skipped | it runs only from `workflow_dispatch` with `publish` ticked, on `main` |
| the deploy job fails on Pages | Settings, Pages, Source must be **GitHub Actions** (step 1) |

## 2. The mirrors

`umbra` is its own public repository ([ADR 0066](../adr/0066-umbra-is-public.md)): there is no allowlist mirror and no publication audit. `umbra-bootstrapper` is a shim, committed by hand once (see section 6) and then left alone. The one mirror that stays is the Omarchy theme.

**`mirror.yml`, automatic.** Every push to `main` splits each project of `projects.tsv` (today the Omarchy theme, to `omarchy-umbra-theme`) and pushes it if it changed. A push that does not change the theme pushes nothing and needs no token.

- Secret `MIRROR_TOKEN`: fine-grained, *Contents: read and write* on `omarchy-umbra-theme` only.
- `remote: Invalid username or token` means the token expired or was revoked: create a new one, replace the secret, then `gh run rerun <run-id> --failed`.
- **Snapshot mode.** `umbra`'s history restarted from one root commit, so the theme's split no longer continues the mirror's history. `scripts/mirror.sh` adds one snapshot commit on top of the mirror's `main` whenever the theme's tree differs. It never forces. From now on every later change to a project becomes one snapshot commit on the mirror's `main`: per-commit history is not published.
- **Theme tags.** A tag `omarchy-umbra-theme/vX.Y.Z` lands only on a mirror `main` commit with the same tree. If the mirror's `main` does not hold that tree yet, `mirror.sh` refuses with "push main first": let the push to `main` take its snapshot, then push the tag again. Tags are re-created on the new history only when a theme release is cut.
- `FAIL … not a fast-forward` for any other reason: someone pushed to the mirror directly. Do not force: bring that commit into `themes/omarchy/umbra` here first.

## 3. First run on the work machine

The full checklist is [First run on the work machine](../../ai/orchestrator/README.md#first-run-on-the-work-machine); in short:

1. WSL2 with systemd: `[boot] systemd=true` in `/etc/wsl.conf`, then `wsl --shutdown` from Windows.
2. No personal GitHub credentials on the machine. The one-liner (its URL stays stable; it hands over to this repository's installer):
   ```sh
   curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
   umbra apply --mode work          # records the Mode; installs uv and the tools
   umbra mode && umbra doctor       # work Mode; nothing red
   ```
   Sign in to the company `claude` and `copilot`.
3. `~/.config/umbra/orchestrator.toml` from `~/.local/share/umbra/ai/orchestrator/orchestrator.example.toml` (JIRA URL, project key, Active Projects); `~/.config/umbra/secrets.env` with `JIRA_TOKEN` (and `JIRA_EMAIL` on Atlassian Cloud), mode 600.
4. `umbra orchestrator check`, then `smoke`, then `scout --dry-run`. Nothing is written until this looks right.
5. One small Ticket labelled `agent-ok`: `scout --once`, `worker` in one terminal, `ui` in another (<http://localhost:8501>). Answer, approve, read the commit on `agent/<KEY>`.
6. Then `umbra orchestrator units` and `systemctl --user enable --now` the three units.

Write down what failed and how long each step took: the first run is also the measurement for the 1:30 install target.

## 4. The fish plugin pins

`umbra setup`'s shell stage installs fisher and two plugins from codeload, pinned in `manifests/fish.json` ([ADR 0064](../adr/0064-fish-is-the-default-shell.md)). A pin's `sha256` is a **content checksum**: the sha256 of one line per extracted file (`functions/`, `conf.d/`, `completions/`), sorted, `<path>\t<sha256 of the file>\n`. It is not the tarball's checksum, because GitHub does not promise byte-stable tarballs.

**Refreshing the pins** (when a plugin version changes, or to set them for the first time):

1. Edit the plugin's `ref` and `url` in `manifests/fish.json`.
2. `scripts/fish-pins.sh` clones each repository at its tag and rewrites every `sha256`. `scripts/fish-pins.sh --sum DIR` prints the checksum of one tree. It needs `git` and `python3` and network access to GitHub.
3. Check that the plugin's `.gitattributes` has no `export-ignore` or `export-subst`: codeload serves `git archive` output, and such a plugin's archive would not match a clone.
4. `go test ./internal/fishplug ./manifests` (`TestFishPinsAreComplete` fails while a pin is empty), then commit `manifests/fish.json`.

**Operator caveat: confirm on the first real e2e run.** The pins in the repository were computed from clones; codeload was not reachable where they were written. On the first `go run ./cmd/umbra-e2e` run with network access, the shell stage must pass on every distro. A `fish plugin <repo>@<ref>: checksum mismatch` in a report means codeload's archive differs from the clone: take the checksum from the archive itself (`tar -xzf` it and run `scripts/fish-pins.sh --sum` on the extracted tree), review why it differs, and only then update the pin.

## 5. Gate G-C1: flow C on a Windows machine

[ADR 0065](../adr/0065-windows-flow-c.md). Nothing in flow C ran on Windows when it was written; this gate is the first run. Use a Windows 10/11 machine you can restart, with a scratch user if possible, Windows PowerShell 5.1 first.

1. **Pin the font.** Download the zip named in `manifests/windows-font.json` (`url`), run `Get-FileHash <zip> -Algorithm SHA256`, put the lowercase hash in `sha256` and commit it. While it is empty the engine installs no font and falls back to Cascadia Mono.
2. **Check the `verify` facts** (each one the code assumes but the plan could not confirm):
   - `wsl --status` exit codes with WSL on and with WSL off;
   - Fedora's online name (`wsl --list --online`);
   - the output when UAC is declined: the PowerShell wrapper must exit 1223 (ERROR_CANCELLED), so `umbra.exe` reports "the administrator prompt was declined";
   - declining UAC on a localized Windows (for example German or Spanish): the same exit 1223 and the same message, though PowerShell's own text is not English;
   - RunOnce opens a console for `umbra.exe` after the restart, and that console resumes interactively: the TUI's Running screen, then the handoff with the saved manifest (for a manifest that creates its user it asks that user's password on the console: check the typing is not echoed; the password is never saved);
   - the RunOnce console stays open after a failure (it runs `setup --resume --pause-on-exit`): break the network before signing in, see the curl failure, and press Enter to close;
   - whether `wsl --install <name> --no-launch` registers the distro before its first launch (`wsl --list --quiet` shows it, and `wsl -d <name>` runs);
   - whether `wsl --install <name> --no-launch` needs elevation on inbox WSL (the code runs it unelevated);
   - an installed plain `Ubuntu` (from `wsl --install` with no name) is offered as "installed: use it" and reused, not a second `Ubuntu-24.04`;
   - `bash` and `curl` are present in fresh Fedora and Arch WSL images;
   - `wsl.exe --exec sh -c <script>` receives the script as one argument after Go's Windows command-line quoting;
   - both `.ps1` files (`install.ps1`, `scripts/e2e-wsl.ps1`) parse and run on Windows PowerShell 5.1, because no PowerShell was available to test them;
   - the Linux report path `/home/<user>/.local/state/umbra/setup/report.json`;
   - the name WSL gives each installed distro, which is what `e2e-wsl.ps1 -Name` must be;
   - Ctrl+C during the TUI's Running screen;
   - the distro picker at 120x30;
   - the format of `umbra.exe`'s Version tag, as pinned in `UMBRA_VERSION` for `install.sh`;
   - Windows exit codes as `umbra.exe` propagates them from `wsl.exe` and `umbra-tui`, including -1 and large unsigned values (for example 4294967295);
   - unsigned binaries (until SignPath): files fetched by `Invoke-WebRequest` carry no Mark of the Web, so SmartScreen should not prompt; note whether Defender scans or flags them.
3. **Run `scripts/e2e-wsl.ps1`** for each distro (ubuntu, fedora, arch) with a scratch `-Name`, from the repository root, for example `.\scripts\e2e-wsl.ps1 -Dist <dir holding umbra.exe> -Distro fedora -Manifest <manifest.json> -Name <name WSL gave the distro>` (`-Manifest` is a Linux setup manifest whose `user.name` is the WSL user; the script generates the password and pipes it to `umbra.exe setup --distro .. --manifest .. --password-stdin --json`). It appends one line (`"runtime": "wsl"`) to `docs\measurements\setup.jsonl` (the default of `-Results`); it prints no line itself, so commit that file. With `-Name` it unregisters that distro at the end, but only when this run installed it (its `distro_install` phase is `ok`); a distro that was already there is left alone, and the script says so. Without `-Name` the distro is left alone. If Windows needs a restart, the script removes the RunOnce value (left in place, it would resume interactively at sign-in, see step 2) and stops with exit 3: restart, sign in, then run the script again with the same arguments; it resumes the pending restart unattended.
4. **Screenshot** the distro picker and the "Umbra" Windows Terminal profile, and add them to the PR or `docs/measurements/`.

Write down every fact that differed from the code's assumption: each one is a fix to S4. When all four steps pass, mark G-C1 met in the design's status line.

## 6. Going public, the person's steps

[ADR 0066](../adr/0066-umbra-is-public.md). Everything here is a GitHub setting, a tag or a push to another repository, so it is yours; the assistant changes none of it. The order matters. (a) The fresh history is force-pushed to `main` and `robert-rocker/umbra-archive` holds the old one; then (b) steps 1 to 5 below, the settings; (c) step 6, the `v3.0.0` tag and its release; (d) only then step 7, the `umbra-bootstrapper` shim; (e) the site; (f) SignPath. Why: the shim's `install.sh` fetches `umbra`'s `install.sh`, which is a 404 until `umbra` is public, and `latest` resolves to `umbra`'s releases, which are a 404 until `v3.0.0` exists. Pushing the shim earlier breaks the one-liner for everyone in between.

1. **Settings, General: make `umbra` public.** (Danger zone, *Change visibility*.)
2. **Settings, Pages:** Source **GitHub Actions**.
3. **Settings, Rules, Rulesets, New branch ruleset**, target `main`:
   - require a pull request before merging;
   - require status checks to pass, with exactly these (the job names `ci.yml` gives, as GitHub shows them):
     - `verify`
     - `core · ubuntu-latest`
     - `core · macos-latest`
     - `core · windows-latest`

     `e2e`, `matrix` and `site` are path-filtered or slow, so they are not required. If a check does not appear in the picker, open any pull request first so GitHub has seen it run;
   - block force pushes;
   - restrict deletions;
   - bypass list: yourself (Repository admin), for emergencies only.
4. **Settings, General, Pull requests:** allow squash merging (the default for a pull request here). Merge commits and rebase merging may stay on or off.
5. **Settings, Secrets and variables, Actions; then Environments; then Dependabot:** delete `SITE_DEPLOY_TOKEN` if it exists, keep `MIRROR_TOKEN`, and review everything else, because nobody but you can read these lists.
6. **The first release.** `v3.0.0` was never tagged; the first release is `v3.0.1`, made by a merge (section 7). The release workflow builds the assets; check that the release lists the archives, `checksums.txt` and `umbra-ai.tar.gz`, and that the build provenance shows with `gh attestation verify <file> -R robert-rocker/umbra`. With `SIGNPATH_ENABLED` unset the signing step is skipped and the Windows binaries are unsigned.
7. **The `umbra-bootstrapper` shim, only after step 6 shows the release.** The one commit that makes it a shim (its `install.sh` downloads `umbra`'s `install.sh` to a temporary file and runs it with your arguments; its `install.ps1` hands over to `umbra`'s; plus a short README). Its history and releases stay, so `v2.x` pins keep resolving. Check it afterwards with `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | UMBRA_NO_AI=1 bash -s -- version` in a scratch `HOME`.
8. **Publish the site:** `gh workflow run site.yml --ref main -f publish=true`, then open <https://robert-rocker.github.io/umbra/>.
9. **Apply to SignPath** (SignPath Foundation, open source): the homepage is `https://github.com/robert-rocker/umbra`, and the download URL is `https://github.com/robert-rocker/umbra#code-signing-policy`. When it approves, set the repository variable `SIGNPATH_ENABLED` to `true` (Settings, Secrets and variables, Actions, Variables), after the signing action is wired in `release.yml`.

## 7. Versions

[ADR 0071](../adr/0071-merges-become-versions.md). Merging a pull request makes the version: `tag.yml` tags the merge and starts `release.yml`. You tag nothing by hand.

| Merged into | The title starts with | Result, after `v3.0.1` |
|---|---|---|
| `main` | `fix:` | `v3.0.2` |
| `main` | `feat:` | `v3.1.0` |
| `main` | `release:` | `v4.0.0` |
| `main` | anything else (`docs:`, `chore:`, `ci:`) | no release |
| `main`, from `dev` | any title | the version `dev`'s candidates were for, or higher if the title says so |
| `dev` | any title | `v3.0.2-rc.1`, then `rc.2`; a `feat:` moves on to `v3.1.0-rc.1` |

A scope is fine (`fix(setup):`). Without a prefix in the title, the branch name counts (`feat/...`, `fix/...`, `release/...`).

**Once:** create `dev` from `main`, and give it the same ruleset as `main` (section 6, step 3). Do not let GitHub delete `dev` when its pull request merges ("restrict deletions" stops it).

**After a release from `main` that did not come from `dev`,** merge `main` back into `dev`. That merge makes no candidate.

| Failure | Fix |
|---|---|
| **tag** failed on a pull request from a fork | its token is read-only: `git tag vX.Y.Z <merge commit> && git push origin vX.Y.Z`; a tag you push starts the release |
| **tag** pushed the tag, but the release did not start | re-run **tag**: it keeps the tag |
| **release** failed | `gh workflow run release.yml --ref vX.Y.Z` |
