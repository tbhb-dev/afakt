---
type: Architecture
title: When secrets fail
description: What a person and a running agent see when a store, a provider, or a secret fails, and what to do.
x-afakt-id: 01magajv3wf30bn1p60gzk19ae
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:19:25Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:19:25Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Failures, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# When secrets fail

Each failure has a code, a message for the person, and a next step. This page lists them for people and agents who build the commands, the web UI, or the gateway.

## Rules

- **afakt doesn't switch to something else.** A locked keychain doesn't send a secret to a file, and a missing secret doesn't make the gateway use another one.
- **An error never contains a value** or text from the vendor's tool.
- **A message ends with what to do next.** If it's a command, the message has the whole command.
- **After a failed `rotate`, the old value remains.** After a failed `create`, the name is still free.

## Store

| Failure | Code | The person sees | What to do |
| --- | --- | --- | --- |
| Locked keychain | `secret-store-locked` | `The keychain on the server is locked.` | Log in at the machine, or run `security unlock-keychain` there. Then repeat the command |
| Denied prompt | `secret-store-denied` | `macOS refused afakt access to the keychain item.` | Repeat the command, and choose **Always Allow** |
| Nobody answers a prompt | `secret-store-locked` | `The keychain asked for permission, and nobody answered.` | Answer the prompt on the server's screen |
| Store doesn't answer | `secret-store-unavailable` | `1Password Connect at vault.example.com doesn't answer.` | Check that service. The server tries again by itself |
| Value too large | `secret-too-large` | `This value is larger than the store allows.` | Choose another store |

The server doesn't stop when its store fails. `afakt secret list` and `view` still work, because they need only the database. `GET /readyz` reports the store as failed.

## Provider

| Failure | Code | The person sees |
| --- | --- | --- |
| Vendor's tool isn't there | `provider-tool-missing` | `The server needs codex 0.52 for this sign-in, and it isn't installed.` |
| Version isn't tested | `provider-tool-untested` | `The server has codex 0.61. This release of afakt works with 0.50 to 0.52.` |
| The person refuses, or the vendor does | `sign-in-refused` | `OpenAI didn't approve the sign-in.` |
| The provider hangs, or the person is away | `provider-timeout` | `The sign-in wasn't finished after 15 minutes.` |
| Crash, or output that it doesn't recognize | `provider-failed` | `The provider codex-login stopped with an error.` |
| Ctrl-C in the terminal | `cancelled` | `Cancelled. Nothing was saved.` |
| The vendor refuses a new value | `value-refused` | `Anthropic didn't accept this key.` |

If the vendor had already granted access, one more line follows: `OpenAI may still list this sign-in. Remove it at:` and the address.

## Secret

| Failure | Code | The person sees |
| --- | --- | --- |
| No such name | `secret-not-found` | `There's no secret named codex-primry.` Then the closest names |
| Record without a value | `secret-missing` | `The store has no value for codex-primary.` Then `afakt secret rotate codex-primary` |
| Expired or revoked | `secret-needs-rotation` | `OpenAI no longer accepts codex-primary.` Then `afakt secret rotate codex-primary` |
| A refresh is running | `secret-refreshing` | `codex-primary is being refreshed. Try again in a minute.` |
| Still in use | `secret-in-use` | `The profile codex:primary uses this secret.` |
| Audit log doesn't work | `audit-unavailable` | `The server can't record this call, so it refused it.` |

## Running agents

An agent never sees anything about a secret. Its model requests fail in the form that its vendor uses, because its own program already handles that form:

| Situation | Status | What the agent's program does |
| --- | --- | --- |
| A refresh takes up to 60 seconds | None, the request waits | Waits |
| A refresh takes longer | `503` with `Retry-After` | Tries again |
| Store locked or unavailable | `503` with `Retry-After` | Tries again. A value that the gateway already has in memory still works |
| Secret expired, revoked, or missing | `503` with the error type `afakt_credential_unavailable` | Tries again, then stops |

**The gateway never passes on the vendor's `401`.** At that status, the agent's program could ask for a new sign-in inside the workload, and nobody there can give one.

At the last row, the server also pauses the launch and tells the person. After `afakt secret rotate`, the launch goes on (proposed). The work in the workload isn't lost.

## Crashes

| What stops | What happens |
| --- | --- |
| The command | The run ends after 2 minutes, unless the person connects again |
| The provider | `provider-failed`. The server deletes the folder |
| The server, during a sign-in | The provider ends, and the person starts again. The next start deletes the folder |
| The server, during a refresh | Another instance or the next start [recovers](rotation.md#after-a-crash) |

## Open questions

1. **Does the server pause a launch whose secret needs a person?** Recommendation: yes. Otherwise the agent's program gives up, and its work so far ends with it.
2. **Does each vendor's program try again after a `503` with `Retry-After`?** Recommendation: test it for `claude`, `codex`, and `agy`, and choose the status that each one handles.
