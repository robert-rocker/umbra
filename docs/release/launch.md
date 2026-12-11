# Launch kit (v1.0)

This is the v1.0 launch kit, kept as the record of that launch. For the public `umbra` and its `v3.0.0` release see the [runbook](runbook.md#6-going-public-the-persons-steps) and [ADR 0066](../adr/0066-umbra-is-public.md).

Related: [release plan](v1.0-plan.md) · [release notes](release-notes-v1.0.md) · [announcements](announcements.md).

## Launch-day checklist (Sun Dec 28)

Do the steps in order. A step that fails stops the launch; Dec 29–31 is the buffer.

### Before tagging

- [ ] The full `matrix` run on the release commit is green, and the run's URL is noted here: `____`
- [ ] `scripts/verify.sh` passes on the release commit.
- [ ] The manual checklist in `docs/testing.md` is ticked for real WSL (Ubuntu, Arch) and one real Omarchy.
- [ ] Every issue on the "v1.0" milestone is closed or moved, and each cut item has a line under "Known limits" in the release notes.
- [ ] No *(pending …)* marker is left in the release notes or the announcements.
- [ ] `scripts/test-privacy.sh` passes, and `python3 -I scripts/privacy-scan.py tree .` is clean with `UM_PRIVACY_WORK_TERMS` set.
- [ ] CHANGELOG: "Unreleased" renamed to `1.0.0` with the date.

### Tag and release

- [ ] Root tags: `v1.0.0`, `umbra-bootstrapper/v1.0.0`, `omarchy-umbra-theme/v1.0.0`. The mirror workflow turns the last two into `v1.0.0` on the mirrors.
- [ ] The release workflow on `umbra-bootstrapper` finishes: archives, `checksums.txt`, the signature, SBOMs, provenance, `install.sh` and its sha256.
- [ ] Verify the release by hand with the commands in the release notes.
- [ ] Put the `install.sh` sha256 into the release notes and the site; publish the release notes.
- [ ] A fresh WSL distro: run the pinned command from the release notes, end to end, then run it again.

### Site

- [ ] Publish (`site` workflow, `publish=true`). The address answers 200.
- [ ] `node scripts/links.mjs` passed in that run; open the landing page, one docs page and the reference page on a phone.
- [ ] Lighthouse on the live address: performance and accessibility at least 90. Scores: `____`

### Announce

- [ ] Blog post, then Mastodon, then Show HN, then one subreddit. One at a time, an hour apart, so each gets answers.
- [ ] Pin the release on the repo; set the repo's description and site link.
- [ ] Stay reachable for four hours after Show HN.

### If something is wrong

- A bad release asset: delete the release and the tag, fix, tag `v1.0.1`. Never move a published tag.
- A bad `main`: the pinned command still installs `v1.0.0`; revert the commit on `main`.
- The site: re-run the `site` workflow from the last good commit.

## The first 48 hours

**Goal:** every report gets a first answer within a day, and anything that breaks an install gets a fix or a documented workaround within two.

### Where reports arrive

| Place | Check |
|---|---|
| GitHub issues on `umbra-bootstrapper` and `omarchy-umbra-theme` | every 3 hours while awake |
| Show HN thread, the subreddit post, Mastodon replies | the same |
| GitHub security advisories | once a day; answer the same day |

### Labels

`bug`, `install-blocker`, `platform:wsl`, `platform:ubuntu`, `platform:arch`, `platform:omarchy`, `docs`, `question`, `enhancement`, `needs-info`, `good first issue`.

### Triage, in this order

| Kind | Sign | First answer | Action |
|---|---|---|---|
| **P0 security** | secrets exposed, a command run as root that should not be, a checksum bypass | same day | move to a private advisory; fix; release; then disclose |
| **P0 data loss** | a user file overwritten with no backup | within 3 hours | reproduce in a container; if confirmed, put a warning at the top of the README until the fix is released |
| **P1 install blocker** | the command fails on a supported system | within a day | ask for the log (`~/.local/state/um/`); reproduce with `scripts/test-bootstrap.sh`; patch release |
| **P1 promise broken** | a second run changed something; an exit did nothing; Omarchy defaults touched | within a day | add a failing check to the matching scenario first, then fix |
| **P2 unsupported system** | Fedora, macOS, another distro | within a day | thank, label `enhancement`, link the roadmap; do not promise a date |
| **P3 everything else** | wording, colors, requests | within two days | label; batch for `1.0.1` or `1.1` |

### Rules

- Reproduce before fixing. Every fix comes with the check that failed.
- One patch release a day at most. Each needs a green smoke matrix; a full run can follow overnight.
- Say "I don't know yet" rather than guess. Say "not planned" when it is not.
- Do not argue in threads. Answer the technical point once, link the docs, move on.
- Write down every question that the docs should have answered; fix the docs in `1.0.1`.

### After 48 hours

- [ ] Count: installs reported, issues opened, issues closed, patch releases.
- [ ] Move what is left to milestones `1.0.x` and `1.1`.
- [ ] Update the site's roadmap and `STATUS.md`.
