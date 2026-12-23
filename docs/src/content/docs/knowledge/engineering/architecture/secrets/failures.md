---
type: Architecture
title: When secrets fail
description: What a person and a running agent see when a store, a provider, or a secret fails, and what to do.
x-afakt-id: 01magajv3wf30bn1p60gzk19ae
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:10:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Failures, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# When secrets fail

This page is for people and agents who build the commands or the gateway. The [manual pages](../../../../reference/commands/afakt/afakt-secret.1.md#failures) have the codes that a command shows (proposed), and what to do about each. Treat everything here as a proposal, apart from [what's settled](index.md#whats-settled).

## Rules

- **afakt doesn't switch to something else.** A locked keychain doesn't send a secret to a file, and a missing secret doesn't make the gateway use another one.
- **An error never contains a value** or text from the vendor's tool.
- **A message ends with what to do next,** such as the whole command `afakt secret rotate codex-primary`.
- **After a failed `rotate`, the old value remains.** After a failed `create`, the name is still free.
- **When the vendor had already granted access,** the message adds `OpenAI may still list this sign-in. Remove it at:` and the address.

## Store

The [errors of the store](stores.md#interface) `locked`, `denied`, `unavailable`, and `too-large` become `secret-store-locked`, `secret-store-denied`, `secret-store-unavailable`, and `secret-too-large`. When nobody answers a prompt of the keychain within 30 seconds, that's `secret-store-locked` too.

The server doesn't stop when its store fails. `afakt secret list` and `view` still work, because they need only the database. `GET /readyz` reports the store as failed.

## Provider

| What stops | What happens |
| --- | --- |
| The command | The run ends after 2 minutes, unless the person connects again. After Ctrl-C, it ends at once with `cancelled` |
| The provider | `provider-failed`. After a refresh, the server first [looks in the folder](rotation.md#after-a-crash) for a new sign-in. Then it deletes the folder |
| The server, during a sign-in | The provider ends, and the person starts again. The next start deletes the folder |

[Rotation](rotation.md#after-a-crash) covers a server that stops while it writes a new value.

## Private images (proposed)

A private image needs the server with `--local` too, even if the image is in the cache. Without the server, `afakt workload create --local` fails with `server-unreachable`. When the App can't read the image, the code is `token-refused`, and the message has the page where the App gets access.

## Running agents

The gateway answers in the form that the vendor uses, because the agent's own program already handles that form:

| Situation | Status and code | What the agent's program does |
| --- | --- | --- |
| A refresh takes up to 60 seconds | None, the request waits | Waits |
| A refresh takes longer | `503` | Tries again |
| Store locked, and the gateway doesn't have the value in memory | `503`, `secret-store-unavailable` | Tries again |
| Vendor's tool missing for a refresh | `503`, `provider-tool-missing` | Tries again |
| Secret expired, revoked, or missing | `401`, `secret-needs-rotation` | Stops, and shows the message |
| Secret [deleted](rotation.md#deletion) during the launch | `401`, `secret-not-found` | Stops, and shows the message |

The message says what the person who runs afakt has to do. The name of the secret isn't in it.

**In the last two cases, the server also pauses the launch and tells the person (proposed).** Otherwise the agent's program gives up, and its work so far ends with it. After `afakt secret rotate`, the launch goes on. Nobody can rotate a deleted secret. In that case, the person points the profile to another one, and the gateway gets a new grant.

## Open questions

1. **How long do the vendors' programs try again after a `503`?** In tests, Codex tried dozens of times. Recommendation: limit how often one launch can ask, and send `Retry-After`.
