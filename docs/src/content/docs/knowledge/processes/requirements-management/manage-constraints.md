---
type: Procedure
title: Manage constraints
description: How to record a limit from outside that afakt has to live with, and how to keep it true.
x-afakt-id: 01maggj3sneky8tanefh0gmk40
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:16:57Z"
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

- You ran into a limit of something outside afakt, and the design has to allow for it.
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
3. Write who sets the limit in `imposed-by`, such as `macOS`.
4. Start `fact` with `allows`, `requires`, `doesn't provide`, or `forbids`. Then say what.
5. Say in `x-afakt-consequence` what happens when afakt crosses the limit, and where you tried it. End it with a period.
6. List the operating systems that have the limit in `x-afakt-platforms`. A limit of the Linux inside a workload counts for each system whose workloads run that kernel. The planned Windows workloads with a GPU run [Microsoft's](../../engineering/architecture/workloads/vm-images.md).
7. In `x-afakt-look-again`, write which event could make it untrue, such as a new version of macOS.
8. In `sources`, link the source in `resource`, and give it a `title`. A link to a file on GitHub needs the full commit SHA.
9. Set `x-afakt-constraint-status` to `draft`, run `bazel test //docs:records_test //docs:pinned_links_test`, and open a pull request.
10. Write the [requirement](manage-requirements.md) that says what afakt does about it.

### Approve a constraint

The author opens a pull request that sets `x-afakt-constraint-status` to `approved`. An agent that didn't write the constraint reviews it. The maintainer can do it too, but nobody approves their own constraint.

1. Open each link in `sources`, and find the fact there. A source that only mentions the topic isn't enough.
2. Check that afakt can't change the limit. A choice in the design isn't a constraint.
3. Check that the consequence follows from the fact, and that somebody has tried it or the source says it plainly. Try it yourself if neither is true.
4. Compare `x-afakt-platforms` with the source. Look for a newer release that lifts the limit, up to the latest one, and say in the review which release you checked. If the source code of the latest one isn't public yet, check the one before it, and say so.
5. Approve the pull request if you didn't find a problem. Otherwise, say in the review what's missing.

### Check a constraint again

1. Do this when the event in `x-afakt-look-again` happens.
2. Try the limit on the new version.
3. Add the new version to the consequence if nothing changed.
4. Edit the fact if it changed, and set the status to `draft`. Then read each requirement that comes from it again.
5. Set the status to `retired` if the limit is gone, and keep the file. Retire each requirement that has no other origin.

## Done when

- The checks from the steps pass.
- Somebody else can follow the source and find the same fact.
- A requirement comes from the constraint, or the pull request says why none does.

## When to stop and ask

- **The documentation and your test disagree.** Record what the test showed, link both, and ask the reviewer to try it as well.
- **The limit makes a need impossible.** Ask the maintainer, because the need may have to change.
