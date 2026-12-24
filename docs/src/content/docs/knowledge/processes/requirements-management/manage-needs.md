---
type: Procedure
title: Manage needs
description: How to add, change, and retire a need, and who decides that it's right.
x-afakt-id: 01maggj3qgf6vasmj8xhvn2xw0
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:54:14Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 1
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Manage needs

A need says what a person or an agent has to be able to do, in one sentence. It doesn't say how afakt does it. This procedure is part of [requirements management](index.md).

## When to use it

- Somebody asks for something that no [need](/knowledge/product/needs/) covers.
- A need turns out to be wrong, or two needs say the same thing.

Use something else in these cases:

- **You know what afakt must do, and a need already covers it.** Use [Manage requirements](manage-requirements.md).
- **It's a limit that afakt has to live with.** Use [Manage constraints](manage-constraints.md).

## What you need

- A clone of the afakt repository.
- The words that somebody used when they asked, or the problem that they had.
- An answer from the maintainer before you set a need to `approved`.

## Steps

### Add a need

1. Ask what the person wants to do. People often ask for a solution, such as a button. Look for the reason behind it.
2. Read the [needs](/knowledge/product/needs/). If one covers it, stop here and work on requirements for that need.
3. Create `docs/src/needs/<name>.yaml`, and copy the form of another need. [Get an ID](manage-requirements.md#get-an-id) for it.
4. In `title`, give it a short name of at most 40 characters. Lists and pages use it as the label.
5. In `who`, write `operator` or `agent`.
6. In `needs-to`, write what comes after `needs to` in the sentence. Say what the person or agent does, and not what afakt does.
7. Set `x-afakt-need-status` to `draft`.
8. Run `bazel test //docs:records_test`, and open a pull request.
9. Ask the maintainer whether the sentence says what they meant. After a yes, set the status to `approved`.

### Change a need

1. Edit the sentence, and set the status to `draft`.
2. Find the requirements that come from it. The Needs page lists them.
3. Read each one again. Change it or retire it if it no longer follows from the need.
4. Ask the maintainer to look at the need again.

### Retire a need

1. Ask the maintainer first. Only they can decide that nobody needs it any more.
2. Set the status to `retired`. Keep the file, because requirements link to it.
3. Go through its requirements. Retire each one that has no other origin.

## Done when

- `bazel test //docs:records_test` passes.
- The need shows on the [Needs page](/knowledge/product/needs/).
- The sentence still makes sense to somebody who doesn't know how afakt works.

## When to stop and ask

- **A need conflicts with another one.** Ask the maintainer which one comes first.
- **You can't say who needs it.** Ask whoever brought it up. A need that nobody has is a guess.
