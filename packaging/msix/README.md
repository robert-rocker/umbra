# Microsoft Store MSIX Packaging

Umbra ships unsigned standalone `.zip` binaries on GitHub Releases alongside an MSIX bundle (`umbra.msixbundle`) intended for **Microsoft Store** distribution.

When an MSIX bundle is ingested through Microsoft Partner Center, Microsoft signs the package and its executables (`umbra.exe` and `umbra-tui.exe`) with the Microsoft Store certificate. Store-signed installs satisfy Windows 11 **Smart App Control** automatically and expose `umbra`, `um`, and `umbra-tui` on `PATH` through `<uap5:AppExecutionAlias>`.

## Contents

- `AppxManifest.xml.in` — MSIX package manifest template declaring `runFullTrust` and App Execution Aliases for `umbra.exe`, `um.exe`, and `umbra-tui.exe`.
- `Assets/` — Required Microsoft Store PNG tiles derived from `brand/logo/eclipse.svg` (`50x50`, `44x44`, `48x48` unplated, `150x150`, `310x150`).
- `pack-msix.ps1` — Builds `umbra_windows_x64.msix`, `umbra_windows_arm64.msix`, and `umbra.msixbundle` using Windows SDK `makeappx.exe`.

## One-time Microsoft Partner Center Setup

1. Reserve the app name (**Umbra**) in [Microsoft Partner Center](https://partner.microsoft.com/dashboard).
2. Under **Product management -> Product Identity**, copy your assigned values and set them as GitHub repository variables (`Settings -> Secrets and variables -> Actions -> Variables`):
   - `MSIX_IDENTITY_NAME` (e.g., `12345robert-rocker.Umbra`)
   - `MSIX_PUBLISHER` (e.g., `CN=XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX`)
   - `MSIX_PUBLISHER_DISPLAY_NAME` (your Partner Center publisher display name)
3. Tag a release (`vX.Y.Z`) — `.github/workflows/release.yml` automatically builds `umbra.msixbundle` on `windows-latest` and uploads it as both a workflow artifact and a release asset.
4. Upload `umbra.msixbundle` in Partner Center. For the `runFullTrust` capability justification, explain:
   > Umbra is an open-source developer environment CLI and interactive setup wizard that configures PowerShell 7 profiles, Windows Terminal color fragments, developer packages via winget, and optional WSL2 Linux environments on behalf of the developer.
5. Once published, note your Microsoft Store Product ID (e.g., `9N...`) and set `$env:UMBRA_MSSTORE_ID` (or set the default in `install.ps1`) so Windows users get the Store-signed install automatically via `winget`.

## Local Validation

```powershell
# Validate manifest XML and staging layout (no Windows SDK required):
pwsh -NoProfile -File packaging/msix/pack-msix.ps1 -Version v3.0.0 -ManifestOnly -OutDir build/msix

# Pack a full x64 + arm64 .msixbundle locally (requires Windows SDK makeappx.exe):
pwsh -NoProfile -File packaging/msix/pack-msix.ps1 -Version v3.0.0 -OutDir build/msix
```
