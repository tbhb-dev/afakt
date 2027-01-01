---
type: Index
title: Experiences
description: How each screen gets designed before anyone builds it, starting with its objects.
status: draft
tags: [web-ui, experiences]
sidebar: {label: Overview, order: 0}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-28T15:33:51Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Experiences

An experience describes one screen. It starts with the question that the screen answers, and lists everything on it in the order of importance. It also has the words for an empty list, old data, and errors. **Nobody builds a screen before its page exists here,** as rule [`web-041`](../../../../../rules/engineering/web.yaml#web-041) says. [Some changes need an RFC too](../../processes/knowledge-management/web-ui-mockups.md).

| Experience | The question it answers |
| --- | --- |
| [Server](server.md) | Is something wrong with this server, and which version does it have? |
| [LLM profiles](llm-profiles.md) | Which profiles can agents use, and what do the others need? |
| [Secrets](secrets.md) | Which secret stops working next, and what stops with it? |
| [Workers](workers.md) | Which computers can take agents' work, and which of them need a person? |

## Planning screens for Apple devices

Use the same objects and actions as the web UI. Start with setup and recovery on the Mac, triage on iPhone, and reviewing evidence on iPad. Before building each new screen, write its experience and get approval for an RFC with a [runnable mockup](../../processes/knowledge-management/web-ui-mockups.md). See the [Apple client charter](../../rfcs/0032-apple-clients/index.md).

## Objects first

The method is Sophia Prater's Object-Oriented User Experience (OOUX). It [divides a product by its objects](https://ooux.com/what-is-ooux), where most teams divide it by features or steps. What people can do [comes after the objects](https://alistapart.com/article/object-oriented-ux/). The process for it looks at Objects, Relationships, Calls to action, and Attributes (ORCA). Each stands for a question:

| Part | Question |
| --- | --- |
| **O**bjects | What does the person have in mind? For example, a server or a profile |
| **R**elationships | How do they belong together, and how does somebody get from one to the next? |
| **C**alls to action | Who can do what with each one? |
| **A**ttributes | What does the person have to know about it, and what first? |

Something is an object if [it has parts, there can be more than one, and it matters to somebody](https://alistapart.com/article/how-to-sell-ux-research/). A table or a menu only shows objects, so it isn't one.

## Four rounds

The process has [four rounds](https://ooux.com/masterclass-ooux-certification), and each asks all four questions again. What you learn in one can send you back to an earlier one.

| Round | What you do | What comes out for afakt |
| --- | --- | --- |
| Discovery | Collect the nouns in the need, the terms, and the API, and find out how they connect | The objects and their relationships, with a first list of actions and attributes |
| Requirements | Say what each part means, how it works, and when it changes | The object's records, with a route and a field for each attribute and words for each state |
| Prioritization | First decide what comes now, later, or never. Then put the rest in the order that helps the person | Attributes in order, and actions marked as first version or later |
| Representation | Make the screen from the parts of the [design system](../../design/index.mdx), and try it with a real server's answers | The screen, and what the trial changes on its page |

## Objects come from the domain model

- **Each object is a [term](/knowledge/terms/) or a [system](/knowledge/engineering/systems/) of afakt.** An experience adds none of its own.
- **The [catalog](/knowledge/product/objects/) has a record for each object,** in `docs/src/objects/`, and a page for each one. Every part of an object has a record of its own too, in a folder of `docs/src/` that's named for its type: `relationships`, `calls-to-action`, or `attributes`. An object has at least one of each.
- **Whatever is true on each screen goes into those records.** That includes the API's fields, the words for each value, and anything that no screen may show.
- **An experience has the rest,** which is true of one screen only. It ranks the attributes and says where each goes. It also marks the first version, and has the words for loading and for errors.
- **If a screen needs another object, the domain model changes first,** in a pull request before the experience.
- **The code has the same names.** For example, `llm-profiles` is the name of the page here and of the folder in `web/src/modules/`.

## The finished design

Someone can start on the screen when its page says all this:

1. Which question the screen answers, who asks it, what they decide with the answer, and how soon they need it.
2. What the person notices, what it means, what comes next, and what they do then. This is also the place for draft alarms. Some show on the screen, and the page is as plain about each one that the screen has no way to show, because a quiet screen must never suggest more than it knows.
3. Its [display level](../../design/foundations/display-levels.mdx) and alarms.
4. Its objects.
5. Which of their relationships and attributes appear, and in what order.
6. What the screen says while it loads, when it's empty, after an error, and when its data is old.
7. Every action that it offers, and the version that brings it.
8. How old its answer may be, and how the screen keeps it that new.

The screen itself is ready when it does what the page says with the answers of a real server. After that, a change to one of them changes the other in the same pull request.
