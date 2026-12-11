# 0037 · umbra-setup: the bootstrapper's TUI and Umbra's entry point

- Status: Accepted (approved: G1, 2026-11-04)
- Date: 2026-11-04
- Amends: 0016 (removed 2026-11-07) (the gum selector became the fallback, then was removed; see [0038](0038-umbra-setup-release-verification.md))

## Context

`install.sh` asks with a gum multi-select (ADR 0016) and then hands off to `bootstrap.sh`, whose phases print plain log lines. The operator wants a modern interactive TUI on The Elm Architecture, as `um` already uses (ADR 0030), in the Umbra brand. They also want Umbra to grow into a full ecosystem with many more tools, with this TUI as where new users start (setup-tui G0: D1, D3, D4, D6 and the follow-up answers, recorded word for word in [`docs/setup-tui/STATE.md`](../setup-tui/STATE.md)). The bootstrapper must keep working without any other Umbra repo (ADR 0014).

## Decision

- A new Go binary, `umbra-setup`, lives in the bootstrapper repo (`cmd/umbra-setup`, `internal/…`). It does not import `um` code. It shares the theme through generation: `themes/generate.py` writes a second `tokens_gen.go` (ADR 0013).
- Stack: Bubble Tea v2, Lip Gloss v2, Bubbles v2 and huh v2, at the versions `um` pins in `ai/cli/go.mod`. The Elm rules E1–E6 of `docs/um-tui/ux-spec.md` §1.1 apply unchanged, each with its test.
- It is a front end only. It chooses (profile, components, variant), shows the plan and runs `bootstrap.sh` with the same flags a user could type. The phases stay bash and chezmoi under ADR 0023, and it reports their progress through the event stream of ADR 0040.
- It is the entry point for new users and also a manager that can be re-run: a second run opens with the stored selection (chezmoi data) and can add components or change the variant or the profile. Re-running stays idempotent, as it is today.
- Its messages are in English and Spanish, resolved the same way as `um` (ADR 0033): `UM_LANG`, then `LC_ALL`, `LC_MESSAGES`, `LANG`, with Spanish for `es*` and English otherwise.
- It follows the brand as is: role tokens, one light per view, 70/20/7/3, and the voice rules of `um`. The style comes from shape (borders, glyphs, states) and from the two gradients already in the map. No new colors.
- A home dashboard in the style of [mirador](https://github.com/jchultarsky/mirador) is a later decision with its own ADR. This ADR covers setup and the component catalog only.

## Consequences

- The bootstrapper repo gains Go source, so Go is needed to build it but not to run it. Users get a prebuilt binary (ADR 0038). Without one, the flags path (`--yes`, `--components`) is unchanged.
- Two Go programs (`um`, `umbra-setup`) hold the same theme code until a shared module is worth its cost.
- Removing a component again is not supported by the phases today. Until a later decision, the manager shows a component as installed and does not offer to remove it.

## Revisit when

- The dashboard ADR is written: `umbra-setup` may then become one screen of a larger `umbra` TUI.
- A part of the bootstrapper moves to Rust (ADR 0039 keeps the catalog language-neutral for that).
