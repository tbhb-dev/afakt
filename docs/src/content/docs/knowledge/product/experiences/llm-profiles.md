---
type: Experience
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

## What to notice

| What the person notices | What it means | What comes next | What they do |
| --- | --- | --- | --- |
| No profile has a box | afakt knows of no profile that needs a person | Nothing | Leave them alone |
| A box says that a secret doesn't work | Agents can't use that profile | [Its agents stop](../../../../../alarms/account-needs-sign-in.yaml), and new ones can't start | Copy the command, or follow the help in the box |
| The server didn't send its profiles | Nothing about the profiles | Unknown | Go to the [server](server.md) |
| The answer is old | Nothing about now | Unknown | Refresh |

The list doesn't load secrets. That hides a [closed keychain](../../../../../alarms/keychain-closed.yaml): a profile whose secret the server hasn't loaded yet still says "Not loaded yet."

## Objects

| Object | On this screen |
| --- | --- |
| [LLM profile](../../../../../objects/llm-profile.yaml) | One row each |

A profile's [secret](../../../../../objects/secret.yaml) is an object too. This screen shows only its name, and never its value.

## Relationships

| From a profile to | How a person gets there |
| --- | --- |
| Its [server](server.md) | The navigation, on every screen |
| Its secret | The secret's name is in the open row, or in the command of the profile's box. A link from the name to [Secrets](secrets.md) comes later, once that screen exists |
| Its workloads | Later, when workloads have an experience |
| Its project | Later, when a server can have more than one project. Until then, the screen shows none |
| The agents that list it | Later, when agents have a screen. [Their design proposes](../../engineering/architecture/agents/identity.md) that an agent only uses the profiles on its list |

A profile also has one provider. Its name is in the row, and providers have no screen. More than one profile can use [the same secret](../../engineering/architecture/secrets/access.md#llm-profiles).

## Calls to action

| Action | When |
| --- | --- |
| Open the list | First version |
| Open a row, for the name of the secret and the dates | First version |
| Copy the command of a box | First version, once a command exists |
| Refresh. The screen also does it when its window gets the focus again | First version |
| [Check](../../../../../objects/llm-profile.yaml) one profile, after a sign-in | Later |
| Create a profile, give it another secret, or delete it, after a sign-in | Later. Until then, the [command](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) and the [API](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) do that |

Anyone who can open the address can take the first four. For the others, see [who can take each one](../../../../../objects/llm-profile.yaml).

**Opening the list or a row never loads a secret.** Loading one can open a question on the Mac's screen, and nobody expects that from looking at a page. An open row shows what the list already sent, without another request. The API's [route for one profile](../../engineering/architecture/secrets/access.md#api) does load its secret. Nothing in the first version uses that route.

## Attributes

Most important first. Routes, fields and the words for each value are in the [catalog](../../../../../objects/llm-profile.yaml).

| Rank | Attribute | Why it's there |
| --- | --- | --- |
| 1 | Provider | It says which agents can use the profile |
| 2 | Name | It tells two profiles of one provider apart |
| 3 | State | It says whether an agent can use the profile now |
| 4 | Reason | It says what to do. The screen shows it whenever the answer has one, also for a profile that's ready |
| 5 | Time of the answer, by the browser's clock | An old answer says nothing about now |
| 6 | Name of the secret | It says which secret to replace. In the open row, or in the box's command |
| 7 | Dates | They say when somebody created the profile, and when it last changed. Only in the open row |

**A profile that needs a person has a box above the list,** which shows its provider and name, its state, one sentence, and the command to copy. The box has no dates. The other profiles are rows. Within both groups, the order is the server's, with the newest first.

For `needs-rotation` and for the reason `secret-refused`, the command is `afakt secret rotate NAME`, with the name of the profile's secret. **The screen never shows a command that doesn't exist.** Until that one does, the box has the sentence with its link to the help. For `secret-deleted`, there's nothing to rotate, and no command gives a profile another secret yet.

### States of a profile

A profile needs a person when its state says so in the catalog, or when it has a reason.

- **After each restart of the server, every working profile is `not-loaded`.** That's normal. The row looks as quiet as a ready one, because the person doesn't have to do anything.
- **The list doesn't load secrets,** so it never has the state `unavailable` or a reason about the server's store. Only the route for one profile sends those, and the screen doesn't use it. If the server can't read a secret that it hasn't loaded yet, the row still says "Not loaded yet."
- **A value that isn't in the catalog** shows up as the server wrote it, and its profile counts as one that needs a person.

## How old the answer may be

A request goes out when the screen opens, on Refresh, and when the window gets the focus again. There's no timer. In a window that nobody touches, the rows show what was true at the time of the answer.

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
