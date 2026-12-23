---
type: Process
title: Requirements management
description: How people and agents decide what afakt must do, write it down, and check that it's what somebody needs.
x-afakt-id: 01maggj3nbftcb76hxhahay4a4
x-afakt-process-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:54:14Z"
sidebar:
  label: Overview
  order: 0
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Requirements management

Agents build most of afakt, and each requirement tells them what afakt must do, and why. Requirements come from needs, which say what a person or an agent has to be able to do. They also come from constraints, the limits from outside that afakt can't change.

## Goals

- Every requirement says where it comes from.
- An agent can build from a requirement without asking about its purpose.
- An approved requirement says how to show that afakt meets it.
- The result is useful to somebody, and not only correct.

## When it runs

| Event | What to do |
| --- | --- |
| Somebody wants afakt to do something new, or a need has changed | [Manage needs](manage-needs.md) |
| Something outside of afakt sets a limit, or that limit changes | [Manage constraints](manage-constraints.md) |
| A need, a constraint, or a page of the threat model calls for something that afakt must do | [Manage requirements](manage-requirements.md) |

Nobody has written down how to try a finished feature against its need yet.

## Who does what

| Who | Does |
| --- | --- |
| The maintainer | Decides whether a need is right. Can step in on any requirement. |
| An agent that works on intent | Finds out what people and agents need, and prepares each need for the maintainer |
| An agent that works on architecture | Turns needs and constraints into requirements, and never changes a need |
| A reviewer that didn't write it | Checks each requirement against what it comes from |
| An agent that builds | Works from the requirements, and doesn't read the needs |

## What comes out

Each record is a YAML file of its own. The site makes its pages from them.

| Record | Says | Files | On the site |
| --- | --- | --- | --- |
| Need | What a person or an agent has to be able to do | `docs/src/needs/` | [Needs](/knowledge/product/needs/) |
| Constraint | A limit from outside | `docs/src/constraints/` | [Constraints](/knowledge/engineering/constraints/) |
| Requirement | What afakt must do | `docs/src/requirements/`, in the folder of its system | [Requirements](/knowledge/engineering/requirements/) |
| System | A part of afakt that has requirements | `docs/src/systems/` | [Systems](/knowledge/engineering/systems/) |

## Which record to write

| What you have | Write |
| --- | --- |
| A goal that a person or an agent has | A need |
| Something that afakt can't change, such as a limit of an operating system | A constraint |
| Something that a user of afakt would notice if it broke | A requirement |
| A rule for the code, such as the size of an interface | A rule on a [standards page](../../engineering/rules/index.md) |
| A design choice | None of these. Write the choice where its design is. |

## How to tell that it works

- The list has no requirement that comes from nothing. The checks refuse one.
- A need without requirements is fine. It means that nobody has worked on it yet.
- A feature that meets its requirements and still isn't useful shows a need that's missing or wrong.
