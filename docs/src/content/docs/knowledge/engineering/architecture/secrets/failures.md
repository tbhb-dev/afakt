---
type: Architecture
title: When secrets fail
description: What a person and a running agent see when a store, a provider, or a secret fails, and what to do.
x-afakt-id: 01magajv3wf30bn1p60gzk19ae
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:44:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:44:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Failures, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# When secrets fail

This page is for people and agents who build the commands or the gateway. The [manual pages](../../../../reference/commands/afakt/afakt-secret.1.md#failures) have the codes that a command shows (proposed), and what to do about each. Everything here is a proposal, apart from [what's settled](index.md#whats-settled).

## Rules

- **afakt doesn't switch to something else.** A locked keychain doesn't send a secret to a file, and a missing secret doesn't make the gateway use another one.
- **An error never contains a value** or text from the vendor's tool.
- **A message ends with what to do next,** such as the whole command `afakt secret rotate codex-primary`.
- **After a failed `rotate`, the old value remains.** After a failed `create`, the name is still free.
- **When the vendor had already granted access,** the message adds `OpenAI may still list this sign-in. Remove it at:` and the address.

## Store

The [errors of the store](stores.md#interface) `locked`, `denied`, `unavailable`, and `too-large` become `secret-store-locked`, `secret-store-denied`, `secret-store-unavailable`, and `secret-too-large`. When nobody answers a prompt of the keychain within 30 seconds, that's `secret-store-locked` too.

The server doesn't stop when its store fails. `afakt secret list` and `view` still work, because they need only the database. `GET /readyz` reports the store as failed.

## Creating and refreshing

| What stops | What happens |
| --- | --- |
| The command | The run ends after 2 minutes, unless the person connects again. After Ctrl-C, it ends at once with `cancelled` |
| The vendor's tool, or it prints something unknown | `tool-failed`. After a refresh, the server first [looks in the folder](rotation.md#after-a-crash) for a new sign-in. Then it deletes the folder |
| The provider, with a panic | The same, with `internal-error` |
| The provider or the tool hangs | The same after the [time limit](providers.md#panics-limits-and-cancelling), with `timeout` |
| The server, during a sign-in | The person starts again. The next start ends the tool and deletes the folder |

[Rotation](rotation.md#after-a-crash) covers a server that stops while it writes a new value.

## Private images (proposed)

A private image needs the server with `--local` too, even if the image is in the cache. Without the server, `afakt workload create --local` fails with `server-unreachable`. When the App can't read the image, the code is `token-refused`, and the message has the page where the App gets access.

## Running agents

The gateway answers in the form that the vendor uses, because the agent's own program already handles that form:

| Situation | Status and code | The server pauses the launch |
| --- | --- | --- |
| A refresh takes up to 60 seconds | None, the request waits | No |
| A refresh takes longer | `503` | No |
| Store locked, and the gateway doesn't have the value in memory | `503`, `secret-store-unavailable` | Yes |
| Vendor's tool missing for a refresh | `503`, `tool-missing` | Yes |
| Secret expired, revoked, or missing | `401`, `secret-needs-rotation` | Yes |
| Secret [deleted](rotation.md#deletion) during the launch | `401`, `secret-not-found` | Yes |

The message says what the person who runs afakt has to do. The name of the secret isn't in it.

**With a pause, the server also tells the person (proposed).** Otherwise the agent's program gives up, and its work so far ends with it. The launch goes on when the cause is gone, such as after `afakt secret rotate`. Nobody can rotate a deleted secret. In that case, the person points the profile to another one, and the gateway gets a new grant.

**In tests, the agents' programs differed in how long they try.** After a `401`, Claude Code and Gemini's own command ended the turn at once, and Codex after up to 5 more tries. After a `503`, Codex ended it after 37 requests in 31 seconds, or after 73 when another program drove it. The gateway sends a `402` at a spending cap, and Codex repeated that 12 or 13 times. Claude Code and Gemini's command repeat a `429` or `529` for minutes, often without a word to the person.

The gateway answers such repeated requests itself, and the vendor doesn't get them. Each `503` has `Retry-After`, which Codex followed after a `429`.
