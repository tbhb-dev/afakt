---
type: Architecture
title: When secrets fail
description: What a person and a running agent see when a store, a provider, or a secret fails, and what to do.
x-afakt-id: 01magajv3wf30bn1p60gzk19ae
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:56:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:44:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Failures, order: 8}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/locked-credential-store.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# When secrets fail

This page is for people and agents who build the commands or the gateway. The [manual pages](../../../../manual/reference/commands/afakt/afakt-secret.1.md#failures) have the codes that a command shows (proposed), and what to do about each.

## Rules

- **afakt doesn't switch to something else.** A locked keychain doesn't send a secret to a file, and a missing secret doesn't make the gateway use another one.
- **An error never contains a value** or text from the vendor's tool. About [`data`](types.md#data), the message gives a field and a rule, with the code `value-invalid`.
- **A message ends with what to do next,** such as the whole command `afakt secret rotate codex-primary`.
- **After a failed `rotate`, the old value remains.** After a failed `create`, the name is still free.

## Store

The [errors of the store](stores.md#interface) get a prefix, such as `secret-store-locked`. Only `too-large` becomes `secret-too-large`. When nobody answers a prompt of the keychain within 30 seconds, that's `secret-store-unanswered`, because the keychain can be open, and the call can still finish later.

The server doesn't stop when its store fails. `GET /api/v1/secrets` and `GET /api/v1/secrets/{id}` still work, because they need only the database. `GET /readyz` doesn't check the store.

## Creating and refreshing

| What stops | What happens |
| --- | --- |
| The command, during a `create` | The [request](access.md#creating-a-secret) ends with its client. The server stops the check and doesn't store the value. If the save has already started, the server finishes it |
| The vendor's tool or the [provider](providers.md#panics-limits-and-cancelling) | `tool-failed`, `internal-error`, or `timeout`. For `agy` and Codex, the server saves a usable replacement before it removes the temporary home |
| The server, during a check | The person sends the value again. The next start ends the tool and deletes its [folder](providers.md#vendors-tools) in `sign-ins`, beside the database |

[Rotation](rotation.md#after-a-crash) covers a server that stops while it writes a new value.

## Private images

The server stores the token and pulls afakt's private image on `POST /api/v1/image-pulls`, checking the publishing workflow's signature on every pull. When there's no usable checked token, the code is `image-token-missing`. When GitHub refuses the token or `tbhb-agent` can't read the package, the code is `image-token-refused`, and the message tells the person to check access or store a replacement token under a new name. Missing images return `image-not-found`, invalid signatures return `image-not-signed`, and other failures return `image-pull-failed`. No command or worker gets a credential for images.

## Running agents

The gateway answers in the form of Anthropic's errors. Claude Code and Codex both show the message in it:

| Situation | Status and code | The server pauses the launch |
| --- | --- | --- |
| An `agy` or Codex sign-in is due for renewal | The request waits up to 60 seconds for renewal and another profile read | No |
| Renewal fails while the previous token still works | The gateway can send the request with that token | No |
| The gateway has no usable access token after renewal | `403`, [`sign-in-not-renewed`](../../faults/sign-in-not-renewed.md) | No |
| Store locked, and the gateway doesn't have the value in memory | `503`, `secret-store-locked` | Yes |
| Store didn't answer in time, and the gateway doesn't have the value in memory | `503`, `secret-store-unanswered` | Yes |
| Secret expired or revoked | `403`, `secret-needs-rotation` | Yes |
| Secret's value missing from the store, or saved before a secret had `data` | `403`, `secret-missing` | Yes |
| Vendor refuses the secret with a `401` | The vendor's own answer | No |
| Secret [deleted](rotation.md#deletion) during the launch | `403`, `secret-not-found` | Yes |

The message says what the person who runs afakt has to do. The name of the secret isn't in it.

**With a pause, the server also tells the person (proposed).** Otherwise the agent's program gives up, and its work so far ends with it. The launch goes on when the cause is gone, such as after `afakt secret rotate`. Nobody can rotate a deleted secret. In that case, the person points the profile to another one, and the gateway gets a new grant.

**In tests, the agents' programs differed in how long they try.** After a `401`, Claude Code and Gemini's own command ended the turn at once, and Codex after up to 5 more tries. After a `503`, Codex ended it after 37 requests in 31 seconds, or after 73 when another program drove it. At a spending cap, the gateway sends a `402`, and Codex repeated that 12 or 13 times. When the gateway refuses a request, the repeats don't go to the vendor. Each `503` from the gateway has `Retry-After`, which Codex followed after a `429`. The supervisor's own `server-unavailable` has none, and neither has the answer of a server that's about to stop. In a later trial with a `503` and `Retry-After: 5`, Claude Code went on for 193 seconds and Codex for 145.

A `429` or `529` from the vendor passes through, and so do the repeats. Claude Code and Gemini's command go on for minutes, often without a word to the person.
