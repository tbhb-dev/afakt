---
type: Procedure
title: Manage constraints
description: How to record a limit from outside that afakt has to live with, and how to keep it true.
x-afakt-id: 01maggj3sneky8tanefh0gmk40
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:54:14Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 2
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Manage constraints

A constraint is a fact about something that afakt can't change, such as an operating system. It says who sets the limit, and what happens when afakt crosses it. This procedure is part of [requirements management](index.md).

## When to use it

- You ran into a limit of something outside of afakt, and the design has to allow for it.
- A new version of that thing changed a limit that has a record.

Use something else in these cases:

- **The limit is a design choice.** Write it in that design.
- **It says what afakt does about a limit.** That's a requirement, so use [Manage requirements](manage-requirements.md). Often you write both.

## What you need

- A clone of the afakt repository.
- A source for the fact, such as the vendor's documentation or a test that you ran.

## Steps

### Add a constraint

1. Check the fact on the real thing if you can. Note the version that you tried.
2. Create `docs/src/constraints/<name>.yaml`, and copy the form of another constraint. [Get an ID](manage-requirements.md#get-an-id) for it.
3. In `imposed-by`, write who sets the limit, such as `macOS`.
4. In `fact`, start with `allows`, `requires`, `doesn't provide`, or `forbids`. Then say what.
5. In `x-afakt-consequence`, say what happens when afakt crosses the limit, and where you tried it.
6. In `x-afakt-platforms`, list the operating systems that have the limit.
7. In `x-afakt-look-again`, write which event could make it untrue, such as a new version of macOS.
8. In `sources`, link the source. A link to a file on GitHub needs the full commit SHA.
9. Set `x-afakt-constraint-status` to `draft`, run `bazel test //docs:records_test //docs:pinned_links_test`, and open a pull request.
10. Write the [requirement](manage-requirements.md) that says what afakt does about it.

### Check a constraint again

1. Do this when the event in `x-afakt-look-again` happens.
2. Try the limit on the new version.
3. If it still holds, add the new version to the consequence.
4. If it changed, edit the fact. Then read each requirement that comes from it again.
5. If it's gone, set the status to `retired`, and keep the file. Retire each requirement that has no other origin.

## Done when

- The checks from the steps pass.
- Somebody else can follow the source and find the same fact.
- A requirement comes from the constraint, or the pull request says why none does.

## When to stop and ask

- **The documentation and your test disagree.** Record what the test showed, link both, and ask the reviewer to try it as well.
- **The limit makes a need impossible.** Ask the maintainer, because the need may have to change.
