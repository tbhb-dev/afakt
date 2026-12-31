---
type: Experience
title: Secrets
description: The list of secrets in the web UI, after a sign-in. Shows which one stops working next, and what stops with it.
status: draft
tags: [web-ui, experiences, credentials]
sidebar: {order: 3}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T04:16:19Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets

**Which secret stops working next, and what stops with it?** A secret that stops working takes its profiles with it, and their agents. The person who runs afakt wants to [see that coming](../../../../../needs/see-whats-going-on.yaml), while there's still time for a new one.

| | |
| --- | --- |
| What the person decides | Which secret to replace now, and which can wait |
| How soon | Days before an end date. Minutes for a secret that's already broken and that an agent needs |
| [Display level](../../design/foundations/display-levels.mdx) | 2: compare the secrets, and see which one needs work |
| Alarms | None until afakt has alarms. Until then, the boxes on top are the only warning on this screen |

**Nobody sees this screen without a [sign-in](../../engineering/architecture/web-ui/auth.md).** The list says which accounts and keys a server has. Building it starts with the sign-in and a route:

1. The web UI's sign-in, with `afakt web open`.
2. One route for a signed-in browser that answers with the secrets and the profiles that use each one, because [a screen that needs both gets a route for it](../../engineering/architecture/web-ui/bff.md). Today, requests about secrets come in [only on the server's Unix socket](../../engineering/architecture/secrets/access.md#api). The new route needs [its own security review](../../engineering/architecture/web-ui/bff.md#routes), which covers each field that the browser gets.

## What to notice

| What the person notices | What it means | What comes next | What they do |
| --- | --- | --- | --- |
| No secret has a box | Nothing that something uses needs a new value within seven days | The row with the fewest days comes to need one | Leave them alone |
| A box counts the days | Its profiles work until the secret ends | Those profiles stop, and their agents | Make a new value before the date |
| A box says that the secret stopped working | Its profiles can't work now | Their agents stop | Take the way out in the box |
| A line says to sign in | Nothing about the secrets | Unknown | Run `afakt web open` |
| The answer is old | Nothing about now | Unknown | Refresh |

The list has no sign for the case that [somebody else may know a value](../../../../../alarms/credential-exposed.yaml).

## Objects

| Object | On this screen |
| --- | --- |
| [Secret](../../../../../objects/secret.yaml) | One row each |

An [LLM profile](llm-profiles.md) appears only by its name.

## Relationships

| From a secret to | How a person gets there |
| --- | --- |
| Its [server](server.md) | The navigation, on every screen |
| The profiles that use it | Their names are in the row, and each is a link to its row on [LLM profiles](llm-profiles.md) |
| The private image | The row of [the token that downloads it](../../engineering/architecture/secrets/access.md#tokens-for-private-images) says “Private image” where a profile's name would be |
| Its project | Later, when a server can have more than one project. Until then, the screen shows none |

## Calls to action

| Action | When |
| --- | --- |
| Open the list | First version |
| Open a row, for the dates | First version |
| Go to a profile that uses the secret | First version |
| Copy the command of a box | First version, once a command exists |
| Refresh. The screen also does it when its window gets the focus again | First version |
| Create a secret, give it a new value, or delete it | Later. Until then, the [API](../../engineering/architecture/secrets/access.md#api) does that, and [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) saves a new one with its profile |

Each action needs the sign-in. **The screen has no way to show a value.**

## Attributes

Most important first. Fields and the words for each value are in the [catalog](../../../../../objects/secret.yaml).

| Rank | Attribute | Why it's there |
| --- | --- | --- |
| 1 | Name | It's what a person types in a command |
| 2 | Type | It says where to get a new one |
| 3 | Profiles that use it | They're what stops with the secret |
| 4 | Expiry | It says how much time there is |
| 5 | State | It says whether the value works now |
| 6 | Reason | It says why not |
| 7 | Time of the answer, by the browser's clock | An old answer says nothing about now |
| 8 | Dates | They say when somebody created the secret, and when it last got a new value. Only in the open row |

**A secret has a box above the list when something uses it, and it needs a new value soon or now.** That means its state needs a person, or it ends within seven days. A profile uses a secret, and so does the download of the private image. All other secrets are rows, the one that ends next first. Those without an end date come last, by name.

### The end of a secret

The server's plan is to [warn 30, seven, and one day ahead](../../engineering/architecture/secrets/rotation.md#expiry). The screen counts from `expiresAt` with the same days. From 30 days on, a row shows the number of days left.

| `expiry` | In the box, within seven days | After the date |
| --- | --- | --- |
| `exact` | Ends in 5 days | Has ended |
| `estimated` | May end in 5 days | May stop on any day |

When a sign-in of Codex or `agy` works and has no known end, the row shows “Renewed by the server.”

A value can still work after its estimated end. The server keeps using it until the vendor refuses it.

### Box contents

Each box has the name, the state or the time left, and one sentence on what stops. For example, “The profile `claude-code primary` stops working.” Then comes the way out:

| Secret | The way out |
| --- | --- |
| A token or a key that a profile uses | The command `afakt secret rotate NAME` |
| A sign-in of Codex or `agy` | The same command |
| A GitHub packages token | A link to [the steps](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-packages-token-through-the-server): make a new token at GitHub, and store it under a new name |

**The screen never shows a command that doesn't exist.** Until `afakt secret rotate` does, the box links to [the steps that work today](../../engineering/faults/provider-refuses-secret.md#what-to-do). A secret that the server's store has lost has [its own steps](../../engineering/faults/secrets-database-mismatch.md#what-to-do).

A provider can also refuse a secret that's `ready`. [LLM profiles](llm-profiles.md) shows that, because the reason belongs to the profile.

## How old the answer may be

A request goes out when the screen opens, on Refresh, and when the window gets the focus again. There's no timer. Most secrets end days ahead, and the screen counts those days with the browser's clock.

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived | Asking the server | Nothing |
| Signed out | The browser has no session | Sign in to see secrets | The command `afakt web open`. Rows from before go away |
| Quiet | The answer has secrets, and none has a box | 4 secrets | The rows |
| Needs a person | At least one secret has a box | 1 of 5 secrets needs you | Its box, then the rows of the others |
| Empty | The answer has none | No secrets yet | The command `afakt llm profile create claude-code primary`, which asks for a new token and saves it |
| Error | The request fails, and there's no older answer | The server didn't send its secrets | A link to the [server](server.md), and the ID of the request if there is one |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old boxes and rows. The rows no longer have the mark for ready |

If the server sends a new state or type, the screen shows its raw name. A secret with a new state also gets a box, when something uses it.
