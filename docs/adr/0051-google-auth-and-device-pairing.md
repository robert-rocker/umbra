# 0051 · Google Tasks connection, device pairing, two-way Tasks

- Status: Accepted (Phase 2 of the two-monorepos plan, approved 2026-11-28; started 2026-11-29: "Both PRs merged, let's continue to the next phase")
- Date: 2026-11-29
- Renumbered: 0050 in `umbra-ai`; 0051 since the import into `umbra` (2026-12-07, [0052](0052-one-monorepo-umbra.md) §3), where 0050 was taken
- Frozen: 2026-11-30 with the hub, tag `hub-poc-final`
- Extends: [0049](0049-umbra-hub-event-stream-poc.md) (the hub)
- Decision D9 of the [two-monorepos plan](../plans/two-monorepos.md): per-device tokens by pairing first; Google sign-in optional and not built here.

## Context

The hub had three gaps for daily use:

1. **Google Tasks needed a refresh token in an environment variable,** obtained by hand.
2. **Every client shared one `HUB_TOKEN`.** A lost phone meant changing it everywhere, and any client could write events as any device.
3. **Reminders went one way only.** Completing a task in Google never reached Umbra.

The plan asked to check two facts against Google's current documentation before building. Checked on 2026-11-29 by web search; `developers.google.com` itself is not reachable from the build environment.

- **Testing status:** an External app in "Testing" gets refresh tokens that expire after 7 days. The exception covers only basic identity scopes, which Tasks is not. Publishing the app ("In production") ends the expiry. Unverified apps show a warning and are capped at 100 users, which is enough for one person. Sources: [Manage App Audience](https://support.google.com/cloud/answer/15549945), [Using OAuth 2.0](https://developers.google.com/identity/protocols/oauth2).
- **Redirect URIs:** they must be HTTPS, except localhost. Hosts cannot be raw IPs, and the host's top-level domain must be on the public suffix list; `.test`-style names are refused. `ts.net` is on the public suffix list, so `https://umbra-hub.<tailnet>.ts.net/auth/google/callback` should be accepted. That is confirmed only when the operator registers the client. Sources: [Web server apps](https://developers.google.com/identity/protocols/oauth2/web-server), [Manage OAuth Clients](https://support.google.com/cloud/answer/15549257).
- **Listing changes:** `tasks.list` takes `updatedMin`. The method reference and the parameter guide disagree on the default of `showHidden`, so every flag is sent explicitly. Source: [tasks.list](https://developers.google.com/workspace/tasks/reference/rest/v1/tasks/list).

## Decision

### Google Tasks connection

- **The flow.** An OAuth "Web application" client, authorization code with PKCE (S256), scope `https://www.googleapis.com/auth/tasks` only, `access_type=offline`, `prompt=consent`.
  - `POST /api/v1/auth/google/start` (authenticated) returns the consent URL. Its `state` is single use and valid 10 minutes; the PKCE verifier is sealed.
  - Google redirects the operator's browser to `GET /auth/google/callback` on the tailnet. Google never calls the hub, so the hub stays off the internet.
  - The callback exchanges the code with its verifier, and fails without a refresh token or without the Tasks scope.
- **Secrets at rest.** The refresh token is sealed with AES-256-GCM. The key is `HUB_SECRET_KEY`, 32 bytes, and never goes in the database. `GOOGLE_REFRESH_TOKEN`, if set, is imported once.
- **A grant that stops working.**
  - A 401 from Tasks drops the cached access token and refreshes once.
  - `invalid_grant` marks the account `invalid` with Google's reason.
  - Google effects then wait in the outbox without spending attempts. Connecting again makes them due at once.
- **What the operator sees.** `status` and `disconnect` (which revokes at Google) are exposed. The app shows a banner when Google asks to connect again.

### Device pairing

- **Codes.** A paired device, or the operator with `HUB_TOKEN`, asks for a pairing code: 8 Crockford base32 characters, `XXXX-XXXX`, single use, valid 10 minutes, stored as a SHA-256.
- **Claiming.** The new device trades the code for its own token, returned once and stored as a SHA-256.
  - `work-*` ids are refused (ADR 0035), and an active id cannot be claimed twice.
  - After 20 failed claims in a minute, claiming is refused.
- **Managing devices.** Devices are listed without tokens and revoked one by one; revocation takes effect at once on HTTP and on the WebSocket. `HUB_TOKEN` stays as the operator's key.
- **A device speaks only for itself.** With a device token, every event's `origin.deviceId` must be that device, on HTTP and on the WebSocket. The operator's key may write for any device (imports, migrations); the hub's own events are internal.
- **Pairing links.** `umbra://pair?hub=…&code=…` is shown as a QR by a paired device. The app opens such a link on the settings page, shows the hub, and asks before claiming; only `https` hubs, or localhost, are accepted. The Obsidian plugin pairs with a typed code.

### Two-way Tasks

- **Polling.** A poller reads the list every `GOOGLE_POLL_INTERVAL_MS` (5 minutes), from a watermark minus one minute of overlap.
- **A change made in Google.** A linked task whose Google state differs, changed in Google after the last toggle made in Umbra, becomes `TASK_STATUS_TOGGLED` with origin `core-server`.
- **A newer change in Umbra** wins; the pending effect sends Umbra's state to Google.
- **No echo.** Toggles from `core-server` are not sent back to Google, and an agreeing poll records nothing.
- **Out of scope here:** tasks that exist only in Google, and deletions. Both are logged and ignored.

## Consequences

- **Setting up a hub.** The operator adds:
  - `HUB_SECRET_KEY`;
  - an OAuth web client with the tailnet redirect URI (`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REDIRECT_URI`);
  - a published consent screen, so the grant outlives 7 days.

  Connecting happens from the app.
- **Existing clients** keep working with `HUB_TOKEN`, which is now the operator's key. Pair each client and stop handing the operator's key to devices.
- **Lost secrets.** Losing `HUB_SECRET_KEY` loses the stored grant; connect Google again. Losing the database does not leak device tokens or the Google grant.
- **Conflicts.** Ordering between Google and Umbra uses Google's `updated` against the HLC wall time of the last local toggle. Clocks a few seconds apart can pick the other side; the next change on either side settles it. Phase 3's conflict visibility covers this case too.
- **Verified with a fake Google server**, which checks PKCE for real: the token endpoint, refresh and revocation, and Tasks create, patch and list. Not verified against Google itself: that needs the operator's OAuth client.

## Revisit when

- **The consent screen cannot be published,** or the `ts.net` redirect is refused: run the consent on the desktop with a loopback redirect, and send the refresh token to the hub.
- **Tasks created only in Google should reach Umbra,** for example into `#inbox`.
- **More than one person** uses a hub: then Google sign-in identifies the person, not only the device.
