---
type: Experience
title: Server
description: The first screen of the web UI. Shows whether the server's checks pass, and its version.
status: draft
tags: [web-ui, experiences, health]
sidebar: {order: 1}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-28T15:33:51Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Server

**Is something wrong with this server, and which version does it have?** The person who runs afakt opens this screen to [see what's going on](../../../../../needs/see-whats-going-on.yaml), without asking an agent. It's the first screen of the web UI, because every server has something to show here.

| | |
| --- | --- |
| What the person decides | Whether to leave the server alone, and if not, where to look |
| How soon | Within minutes of a fault, because agent launches can stop |
| [Display level](../../design/foundations/display-levels.mdx) | 1: the health of the whole server |
| Alarms | None until afakt has alarms. [What to notice](#what-to-notice) has the draft ones. Failed checks come first and stand out |

## What to notice

| What the person notices | What it means | What comes next | What they do |
| --- | --- | --- | --- |
| The checks pass | afakt knows of no fault that it checks for | Nothing | Leave the server alone |
| A check fails | The server answers, but [can't do its job](../../../../../alarms/server-not-working.yaml) | New work fails or waits | Follow the help of the failed check |
| No answer | The [server is down](../../../../../alarms/server-down.yaml), or the browser gets nothing from it | No agent can use a model, and nobody can start one | Start it, or find out what's between it and the browser |
| The answer is old | Nothing about now | Unknown | Refresh |
| A worker or a model account needs a person | The server itself is fine, and some agents can't work | Launches that need it wait or fail | Go to [Workers](workers.md) or [LLM profiles](llm-profiles.md) |

Passed checks are quiet, without color and with nothing that asks for the person. A check that fails gets an outline, a mark, and the word Fails. That's all for now. [Color](../../design/foundations/color.mdx) keeps red and amber for alarms, and afakt doesn't raise any yet. The box is neutral until the fault has an alarm with a level of its own.

Some faults that have a draft alarm don't show here. The keychain has no check, which means that the screen can report passed checks while the server can't [read a secret](../../../../../alarms/keychain-closed.yaml).

## Objects

| Object | On this screen |
| --- | --- |
| [Server](../../../../../objects/server.yaml) | The one that sent the page |

A check is an attribute of the server. Nobody does anything with a check alone, so it isn't an object.

## Relationships

| A server | How a person gets there |
| --- | --- |
| Keeps any number of [LLM profiles](llm-profiles.md) | The navigation, on every screen |
| Keeps any number of [workers](workers.md) | The navigation, on every screen |

This screen always shows one server and never a list, because each server has a web UI of its own at its own address.

### What needs a person elsewhere

This screen shows the health of the whole server, so it also says when something under it needs a person. Each such line has a count and leads to the screen with the details. With nothing to say, there's no line.

| Line | Comes with |
| --- | --- |
| 1 of 3 workers needs you | The first version of [Workers](workers.md), which brings the list to the web listener |
| 1 of 4 LLM profiles needs you | The first version of [LLM profiles](llm-profiles.md) |

The lines come above the checks. At the end of the page, a small window would cut them off, and nobody would know to scroll. When the server's own check fails too, that box goes above these lines. A list that the screen couldn't read has no line, and the screen doesn't say that nothing needs a person.

## Calls to action

| Action | When |
| --- | --- |
| Open the screen | First version |
| Refresh. The screen also does it when its window gets the focus again, and every 30 seconds while it's visible | First version |
| [Restart when idle](../../../../../objects/server.yaml), after a sign-in | Later |

Anyone who can open the address can open and refresh the screen.

## Attributes

The most important one comes first. The [catalog](../../../../../objects/server.yaml) has where each one comes from, and the words for each check.

| Rank | Attribute | Why it's there |
| --- | --- | --- |
| 1 | Address | With more than one server, a person has to know which one this is |
| 2 | Checks | They say what the server can't do right now |
| 3 | Version | It's the first question after an update, and in a report about a fault |
| 4 | Time of the answer, by the browser's clock | An old answer says nothing about now |

The address and the version share one quiet line under the first line. That keeps them in view in a small window.

### Checks

Failed checks come first, and the others follow in the order of the catalog.

- **A name that isn't in the answer** is a service or a file that this server doesn't check. The screen leaves it out, because that's no failure. A service inside the server has no check because it stops with the server.
- **A name that isn't in the catalog** still shows up, as the server wrote it.
- **Passed checks don't prove that the server works,** and the screen doesn't claim that. Some faults have no check, such as [a failed service inside the server](../../engineering/faults/built-in-service-fails.md#detection).

## How old the answer may be

A fault has to show within minutes, also in a window that a person leaves open for hours. For that reason, the screen sends its requests again every 30 seconds for as long as somebody can see it. Nobody should notice a quick refresh unless it brings news. The results stay where they're shown, and an answer that takes longer than 200 ms turns a small spinner at the Refresh button. A request with no answer after ten seconds counts as failed. Hidden windows wait.

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived after 200 ms | Asking the server | A [skeleton](../../design/patterns/loading.mdx) in place of the checks. No check looks passed or failed yet |
| Refreshing | A refresh takes longer than 200 ms | As before it | As before it, with a spinner at the Refresh button |
| Passed | Every check is `true` | 5 of 5 checks pass | The checks |
| Failed | At least one check is `false`. The status is still 200 | 1 of 5 checks fails | The failed checks with their meaning and help, then the others |
| Empty | The answer is `{"status":"ok"}`, because the server has nothing to check | The server answers | It has no checks |
| Needs a person elsewhere | The checks pass, and a list has something for a person | 5 of 5 checks pass | [The lines](#what-needs-a-person-elsewhere), then the checks |
| Half | One of the two routes fails | The part that arrived | Version unknown, or checks unknown |
| Error | Both routes fail, and there's no older answer | The server doesn't answer | How to [start it](../../engineering/faults/server-crash.md#what-to-do) on its own computer |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old results in the past tense, such as Passed, inside a dashed outline with the word Unknown and their time. The version gets the same time |

A check that fails isn't an error of the screen. The server has answered, and its answer is what the person came for.
