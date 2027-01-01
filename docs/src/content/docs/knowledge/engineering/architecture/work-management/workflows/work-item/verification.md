---
type: Architecture
title: Actions and verification in the work item workflow
description: What happens when a person has to act in place of a build, and how afakt verifies the criteria of a work item.
x-afakt-id: 01mb12wmhffqzazy9khg9s4pv1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Actions and verification, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Actions and verification in the work item workflow

This page says how the [work item workflow](index.md) gets a person to act, and how it has the criteria verified.

## A person's action

Sometimes, neither code nor a target has to change, but a person has to do something. An example is to accept the new terms of a store. The item then says that its result is a person's action, and what they have to do (proposed). Its reviewer judges that together with the rest of the text.

- **The item files a [request](../../../request-management/requests.md#kinds) of the kind `Action`.** It goes out once the item is `Ready` and has no more waits.
- **After the request closes as `Fulfilled`, the item goes straight to `Verifying`.** A build isn't necessary. The ending is the evidence, and it records who gave it and when. An agent for `Verify` compares it with the criteria.
- **After `Duplicate`, the item stays in `Asking`** and follows the linked request, whose ending counts in the same way.
- **Any other ending sends the item back to `Writing`,** with the reason (proposed).
- **After a failed verification, the fulfilled request opens again,** with the evidence of the failure. If somebody drops the item first, afakt withdraws the request.
- **If the action alters a [target](../../../change-management/environments.md#targets), it's a change,** and the item needs a plan.

## Verification

Only a real result counts. For code, that's what has merged, and for a change, it's [the target itself](../../../change-management/changes.md#work-items-of-a-change) after the last change of the item. If a criterion is about [a release or an environment](../../../release-management/releases.md#work-items-and-releases), it waits in `Verifying` until a release with the item's merged pulls is out or runs there. For each criterion without a current verification, the workflow looks for a check that already answers it, and creates an agent for `Verify` if there's none.

- **A missing result never leads to another build.** The agent that left it out completes it. If somebody has deleted that agent, a new one verifies the criterion.
- **A failed one leads to a build,** with the commit, the evidence, and the criterion as its inputs. The [maker](../build/maker.md#the-maker) of the first build gets it. If the item has changes, it goes back to `Planning` instead, because the plan has to say whether a pull or a change is missing.
- **Whoever built it doesn't verify it.** Each verification gets a new agent that had no part in the work.
- **After another merge or change for the item, everything starts over,** because the [evidence was about an older result](../../requirements.md#verifications).

An item of the type `Research` takes the same way. Its [build](../build/index.md#kinds) leaves a report instead of code. A short one is a comment on the item, so nothing merges, and the verification looks at that comment.
