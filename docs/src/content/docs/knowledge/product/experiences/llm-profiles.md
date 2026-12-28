---
type: Reference
title: LLM profiles
description: The list of LLM profiles in the web UI. Shows which ones agents can use, and what the others need.
status: draft
tags: [web-ui, experiences, credentials]
sidebar: {order: 2}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-28T16:30:09Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# LLM profiles

**Which profiles can agents use, and what do the others need?** An agent whose profile doesn't work can't use its model. The person who runs afakt wants to [see that](../../../../../needs/see-whats-going-on.yaml) before an agent stops, and without asking one.

## Objects

| Object | On this screen | Defined as |
| --- | --- | --- |
| LLM profile | One row each | [LLM profile](../../terms/llm-profile.md), a term |

A profile's [secret](../../terms/secret.md) is an object too. This screen shows only its name, and never its value.

## Relationships

| An LLM profile | How a person gets there |
| --- | --- |
| Belongs to one [server](server.md) | The navigation, on every screen |
| Has one provider | Its name is in the row. Providers have no screen |
| Uses [one secret, which other profiles can use too](../../engineering/architecture/secrets/access.md#llm-profiles) | The secret's name is in the profile's details. Secrets have no screen |
| Serves any number of [workloads](../../terms/workload.md) | Later, when workloads have an experience |
| Belongs to one project. Its name is unique for its provider and project | Later, when a server can have more than one project. Until then, the screen shows none |

## Calls to action

| Action | Who | When |
| --- | --- | --- |
| Open the list | Anyone who can open the address | First version |
| Open the details of one profile | The same people | First version |
| Refresh | The same people. The screen also does it when its window gets the focus again | First version |
| Check one profile, which loads its secret | The person who runs the server, after a sign-in | Later |
| Create a profile, give it another secret, or delete it | The same person | Later. Until then, the [command](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) and the [API](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) do that |

**Opening the list or a profile's details never loads a secret.** Loading one can open a question on the Mac's screen, and nobody expects that from looking at a page. The details come from the list's answer, without another request. The API's [route for one profile](../../engineering/architecture/secrets/access.md#api) does load its secret. The first version never uses that route.

## Attributes

They come from `GET /api/v1/llm-profiles`, with the most important one first.

| Rank | Attribute | Why it's there | Field |
| --- | --- | --- | --- |
| 1 | Provider | It says which agents can use the profile | `provider` |
| 2 | Name | It tells two profiles of one provider apart | `name` |
| 3 | State | It says whether an agent can use the profile now | `state` |
| 4 | Reason | It says what to do. It's in the row whenever the answer has one, also for a profile that's ready | `state_reason` |
| 5 | Time of the answer | An old answer says nothing about now | The browser's clock when the answer arrived |
| 6 | Name of the secret | It says which secret to replace. Only in the details | `secret_name` |
| 7 | Dates | They say when somebody created the profile, and when it last changed. Only in the details | `created_at` and `updated_at` |

IDs and the revision are for programs, so no screen shows them.

**Profiles that need a person come first.** Within both groups, the order is the server's, with the newest first.

### States of a profile

| `state` | On the screen | Needs a person |
| --- | --- | --- |
| `ready` | Ready | Only with a reason |
| `not-loaded` | Not loaded yet. The server reads the secret when an agent needs it, and only then knows whether that works | Only with a reason |
| `needs-rotation` | Needs a new secret | Yes |
| `secret-deleted` | Has a deleted secret | Yes |
| `unavailable` | The server can't read the secret | Yes |

After each restart of the server, every working profile is `not-loaded`. That's normal. The row looks as quiet as a ready one, because the person doesn't have to do anything.

| `state_reason` | What the row says |
| --- | --- |
| `secret-refused` | The provider refused this secret the last time. [Replace it](../../engineering/faults/provider-refuses-secret.md#what-to-do) if that goes on |
| `secret-needs-rotation` | The secret no longer works. [Give the profile a new one](../../engineering/faults/provider-refuses-secret.md#what-to-do) |
| `secret-missing` | The server's store has lost the secret. Give the profile a new one |
| `secret-deleted` | Somebody deleted the secret. Give the profile another one |
| `secret-store-locked` | The Mac has locked its keychain. [Log in there](../../engineering/faults/keychain-locked.md#what-to-do) |
| `secret-store-unanswered` | The Mac asked for permission, and nobody answered. [Choose Always Allow](../../engineering/faults/keychain-asks-again.md#what-to-do) |
| `secret-store-denied` | Somebody or macOS refused access. [Allow it again](../../engineering/faults/keychain-asks-again.md#what-to-do) |
| `secret-store-unavailable` | The server can't use its store. Its log can say why |
| `audit-unavailable` | The server can't write its audit log, and doesn't read a secret without it. The server's log can say why |

**The list never has `unavailable` or one of the last five reasons,** because it doesn't load the secrets. Only the route for one profile can answer with them. If the server can't read a secret that it hasn't loaded yet, the row still says "Not loaded yet." The API defines the same values for both routes, and the tables have a text for each.

**Every other value** shows up as the server wrote it, and its profile counts as one that needs a person.

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived | Asking the server | Nothing. An empty list would be wrong here |
| Quiet | The answer has profiles, and they don't need a person | 4 profiles | The rows |
| Needs a person | At least one profile does | 1 of 4 profiles needs you | The rows, with that one first |
| Empty | The answer has none | One of the texts below | The next step |
| Error | The request fails, and there's no older answer | The server didn't send its profiles | A link to the [server](server.md), and the ID of the request if there is one |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old rows. They no longer have the mark for ready |

### An empty list

Not every server can have LLM profiles. A profile needs a secret, and the server only saves secrets if it keeps its database in a file. The commands that create both also need the server's Unix socket. `GET /api/v1/health` has the check `database` only with such a file, and the check `socket` only with a socket. The screen chooses its text by these two:

| In the answer | What the screen says | Next step |
| --- | --- | --- |
| `database` and `socket` | No LLM profiles yet. An agent needs one to use a model | The command `afakt llm profile create claude-code primary`, to copy and run on the server's computer. It says so if something else is missing |
| No `database` | This server can't have LLM profiles, because it can't save their secrets. That's how it's set up, and isn't a fault | [What a server needs to save a secret](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#failures) |
| `database`, but no `socket` | No LLM profiles yet. Commands can't create one, because the server has no socket | The [setting for the socket](../../../manual/reference/commands/afakt/afakt.toml.5.md#the-server-table) |
| Nothing, because that request failed | No LLM profiles | A link to the [server](server.md) |
