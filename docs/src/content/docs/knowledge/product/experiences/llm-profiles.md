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

| | |
| --- | --- |
| What the person decides | Whether a profile needs their hands, and what to do with it |
| How soon | Before an agent needs that profile again, which can be minutes |
| [Display level](../../design/foundations/display-levels.mdx) | 2: compare the profiles, and see which one needs work |
| Alarms | None until afakt has alarms. Until then, the boxes on top are the only warning |

## Objects

| Object | On this screen | Defined as |
| --- | --- | --- |
| LLM profile | One row each | [LLM profile](../../terms/llm-profile.md), a term |

A profile's [secret](../../terms/secret.md) is an object too. This screen shows only its name, and never its value.

## Relationships

| An LLM profile | How a person gets there |
| --- | --- |
| Is kept by one [server](server.md) | The navigation, on every screen |
| Has one provider | Its name is in the row. Providers have no screen |
| Uses [one secret, which other profiles can use too](../../engineering/architecture/secrets/access.md#llm-profiles) | The secret's name is in the open row, or in the command of the profile's box. Secrets have no screen |
| Serves any number of [workloads](../../terms/workload.md) | Later, when workloads have an experience |
| Belongs to one project. Its name is unique for its provider and project | Later, when a server can have more than one project. Until then, the screen shows none |
| Is on the list of any number of [agents](../../terms/agent.md) | Later, when agents have a screen. [Their design proposes](../../engineering/architecture/agents/identity.md) that an agent only uses the profiles on its list |

## Calls to action

| Action | Who | When |
| --- | --- | --- |
| Open the list | Anyone who can open the address | First version |
| Open a row, for the name of the secret and the dates | The same people | First version |
| Copy the command of a box | The same people | First version, once a command exists |
| Refresh | The same people. The screen also does it when its window gets the focus again | First version |
| Check one profile, which loads its secret | The person who runs the server, after a sign-in | Later |
| Create a profile, give it another secret, or delete it | The same person | Later. Until then, the [command](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) and the [API](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) do that |

**Opening the list or a row never loads a secret.** Loading one can open a question on the Mac's screen, and nobody expects that from looking at a page. The open row comes from the list's answer, without another request. The API's [route for one profile](../../engineering/architecture/secrets/access.md#api) does load its secret. The first version never uses that route.

## Attributes

They come from `GET /api/v1/llm-profiles`, with the most important one first.

| Rank | Attribute | Why it's there | Field |
| --- | --- | --- | --- |
| 1 | Provider | It says which agents can use the profile | `provider` |
| 2 | Name | It tells two profiles of one provider apart | `name` |
| 3 | State | It says whether an agent can use the profile now | `state` |
| 4 | Reason | It says what to do. The screen shows it whenever the answer has one, also for a profile that's ready | `state_reason` |
| 5 | Time of the answer | An old answer says nothing about now | The browser's clock when the answer arrived |
| 6 | Name of the secret | It says which secret to replace. In the open row, or in the box's command | `secret_name` |
| 7 | Dates | They say when somebody created the profile, and when it last changed. Only in the open row | `created_at` and `updated_at` |

IDs and the revision are for programs, so no screen shows them.

**A profile that needs a person has a box above the list,** which shows its provider and name, its state, one sentence, and the command to copy. The box has no dates. The other profiles are rows. Within both groups, the order is the server's, with the newest first.

For `needs-rotation` and for the reason `secret-refused`, the command is `afakt secret rotate NAME`, with the name of the profile's secret. **The screen never shows a command that doesn't exist.** Until that one does, the box has the sentence with its link to the help. For `secret-deleted`, there's nothing to rotate, and no command gives a profile another secret yet.

### States of a profile

| `state` | On the screen | Needs a person |
| --- | --- | --- |
| `ready` | Ready | Only with a reason |
| `not-loaded` | Not loaded yet. The server reads the secret when an agent needs it, and only then knows whether that works | Only with a reason |
| `needs-rotation` | Needs a new secret | Yes |
| `secret-deleted` | Has a deleted secret | Yes |

After each restart of the server, every working profile is `not-loaded`. That's normal. The row looks as quiet as a ready one, because the person doesn't have to do anything.

| `state_reason` | What the box says |
| --- | --- |
| `secret-refused` | The provider refused this secret the last time. [Replace it](../../engineering/faults/provider-refuses-secret.md#what-to-do) if that goes on |
| `secret-needs-rotation` | The secret no longer works. [Give the profile a new one](../../engineering/faults/provider-refuses-secret.md#what-to-do) |
| `secret-missing` | The server's store has lost the secret. [Give the profile a new one](../../engineering/faults/secrets-database-mismatch.md#what-to-do) |
| `secret-deleted` | Somebody deleted the secret. Give the profile another one |

**The list doesn't load secrets,** so it never has the state `unavailable` or a reason about the server's store. Only the route for one profile sends those, and the screen doesn't use it. If the server can't read a secret that it hasn't loaded yet, the row still says "Not loaded yet."

**A value without words here** shows up as the server wrote it, and its profile counts as one that needs a person.

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived | Asking the server | Nothing. An empty list would be wrong here |
| Quiet | The answer has profiles, and they don't need a person | 4 profiles | The rows |
| Needs a person | At least one profile does | 1 of 4 profiles needs you | Its box, then the rows of the others |
| Empty | The answer has none | No LLM profiles yet | The command to create one |
| Error | The request fails, and there's no older answer | The server didn't send its profiles | A link to the [server](server.md), and the ID of the request if there is one |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old boxes and rows. The rows no longer have the mark for ready |

### An empty list

The screen says "No LLM profiles yet. An agent needs one to use a model." Under that line, the command `afakt llm profile create claude-code primary` is there to copy and run on the server's computer. The command itself says when the server is missing something that it needs.
