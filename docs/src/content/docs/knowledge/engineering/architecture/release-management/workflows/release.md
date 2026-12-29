---
type: Architecture
title: Release workflow
description: How afakt takes one release from its commits to its channels, with the build, the notes, a failed build, newer releases, and withdrawals. Covers the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mb0e8bxqfb6syana1cjr5xey
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Release, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Release workflow

This workflow has one [release](../releases.md) built and described, after a look at the proof for its commits. Then it offers the release to each channel, and a [publication workflow](publication.md) brings it to each destination. If somebody withdraws the release, this workflow has it taken out again. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), while the release isn't [settled](index.md#settled-releases) |
| ID | `release/RELEASE`, with the ID of the release's record and not its version |
| Ends | With the release settled: `released`, `withdrawn`, or `dropped` |
| Starts | Builds of its artifacts and agents for `notes`. It also starts reviews of the release, and one publication workflow for each destination |

The version, the line, and the commits are there from the beginning, and never change.

## States

![An open release starts in proving. Once its commits have their proof, building follows. If they need a repair, the release is dropped as soon as that has merged. After the build, describing follows, and after a second failed build, the release is dropped. With its notes, it goes to offering. A reviewer who asks for changes leads back to describing. After the third problem in a row or a question, describing leads to asking, and the answer leads back. If the version is wrong, the release is dropped. When nothing is missing, offering ends as released, or as dropped if no destination has the release. If somebody withdraws the release, withdrawing follows, also as the start of a later run. Once no destination offers the release, it's withdrawn.](./release.d2)

| State | What happens |
| --- | --- |
| `proving` | The [commits](#proof-for-the-commits) get their checks, and their pulls the missing verdicts |
| `building` | The build system makes the artifacts, their evidence, and the signatures |
| `describing` | A program or an agent writes the [notes](#notes) |
| `offering` | For each channel, the workflow gets [what's missing](#channels), and starts a publication workflow for each destination there |
| `withdrawing` | Each publication workflow takes the release out |
| `asking` | The operator has a question about how to go on |

The record of the release says `open` during the first three. It changes to `released` in the middle of `offering`, when the first destination has the release. In `withdrawing`, it's `withdrawn` already.

The diagram leaves out that somebody can [drop or withdraw](#drop-or-withdraw) the release in other states too. It also leaves out an undone withdrawal, the ways into the middle after a restart, and the end as `released` from `describing`. The table has them.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The release is `open`, and has no artifacts | `proving` | Runs `CheckCommits` |
| Start | It has artifacts, but no notes | `describing` | Writes the notes |
| Start | It has both, and isn't `withdrawn` | `offering` | Works out what each channel lacks |
| Start | It's `withdrawn` | `withdrawing` | The same as in the row for a withdrawal |
| `proving` | Each check has passed, and each pull has its approval | `building` | Runs `StartBuild` |
| `proving` | A check failed or a reviewer asked for changes, and the repair has merged | `dropped` | Runs `DropRelease`, which also opens the next release |
| `building` | The build has succeeded, and all evidence is there | `describing` | Runs `StoreArtifacts`, and writes the notes |
| `building` | The build failed for the first time | `building` | Runs `StartBuild` once more |
| `building` | It failed for the second time | `dropped` | Runs `DropRelease`, which also [writes a `defect`](#a-failed-build) |
| `describing` | There are notes that `CheckNotes` accepts, or an answer to each finding | `offering` | Works out what each channel lacks |
| `describing` | The agent says that the [version is wrong](#a-wrong-version) | `dropped`, or `released` if a destination has the release | Opens the next release, and closes each channel that this one isn't in yet. Then it waits for the publications that run |
| `describing` | For the third time in a row, a launch has failed, the notes weren't valid, or a reviewer has asked for changes | `asking` | Asks the operator. The question has the three reasons and a recommendation |
| `describing` | The agent can't go on without an answer | `asking` | Waits for the answer to the agent's question |
| `asking` | An answer is there | `describing` | Starts `notes` with the question and the answer. The count starts again |
| `offering` | A reviewer asks for changes | `describing` | Starts `notes` with the findings |
| `offering` | Somebody edits the notes | `offering` | The review of the old version and a question about it end as `withdrawn`. The workflow gets new ones |
| `offering` | [Nothing is missing](index.md#settled-releases), and a destination has the release | `released` | Ends |
| `offering` | Nothing is missing, and no destination has it | `dropped` | Runs `DropRelease`, with the newer release or the operator's no as the reason |
| `proving`, `building`, `describing`, `offering`, `asking` | Somebody drops the release while [no destination can have it](#drop-or-withdraw) | `dropped` | Cancels what runs, such as its build, and waits until that has stopped |
| `describing`, `offering`, `asking` | Somebody withdraws the release, and a destination has it or could have it | `withdrawing` | Starts each publication workflow that doesn't run, and then runs `OpenDefects`. Cancels its agent and its review |
| `withdrawing` | Each publication is `withdrawn` or `skipped`, or the operator has [left the release there](publication.md#after-a-refusal). The items exist | `withdrawn` | Ends |
| `withdrawing` | Somebody [undoes the withdrawal](#an-undone-withdrawal) | `offering` | Works out what each channel lacks. The release needs each verdict and yes again |

**A publication goes on while the release is back in `describing`.** That can happen if `beta` has the release already, and the reviewer for `stable` asks for changes. The conditions of `beta` still hold, and the artifacts are the same.

## Proof for the commits

The proof comes before the build, because that's the first step with a high cost. `CheckCommits` looks at the first three [conditions](../releases.md#before-anybody-gets-it):

1. Each commit is on the branch of its line, and its checks have passed.
2. Each pull since the previous release has an approval.
3. If the product has two or more repositories, the checks have also passed for the parts together.

**A pull without a verdict gets its review from the [pull workflow](../../work-management/workflows/pull.md)** (proposed). This one only waits for it.

**A release never changes its commits.** If one of them needs a repair, the release waits until that has merged. Then it can't go out any more, because the repair isn't in it. In one transaction, afakt drops it and opens the next release with both. That one [replaces it](index.md#who-opens-a-release), so nobody has to request it again.

## A failed build

`StartBuild` gives the build system the commits, the version, and the number of the try. The system makes the artifacts and signs their origin itself.

- **Only one result counts.** `StoreArtifacts` accepts it from the newest try, and only if the release has no artifacts yet. Another build of the same version can have another digest, and then nobody would know which one is the release.
- **Only one build runs at a time.** The second try has to wait until the build system says that the first one is over. If no answer comes for an hour, afakt tells somebody. If the system no longer knows the build, it counts as failed.
- **Missing evidence is a failure too.** That's the case if an artifact has no list of its contents, or if the proof of its origin names other commits or another builder.
- **An outage doesn't count.** If a [known fault](../../work-management/waiting.md#kinds-of-wait) explains the failure, the workflow waits for its end.

After the second failure, `DropRelease` does this in one transaction:

1. It sets the release to `dropped`, with the reason. Nobody gets this version again.
2. It looks for an open `defect` about failed builds of this line, and adds the release there. Without one, it writes a new item, with the two logs as its origin.
3. It opens the next release if the [start of the product](index.md#who-opens-a-release) calls for one. With `merge`, something has to have merged since. With `request`, only another request counts.

The [work item workflow](../../work-management/workflows/work-item.md) takes the item from there, and work on it [waits for the operator's yes](index.md#work-items-from-these-workflows). A program writes it, and not an agent, so a failure of this workflow can't leave a dropped release without its `defect`.

## Notes

A program writes the notes from the titles of the pulls. An agent for `notes` does it in these cases:

- The version is `semantic`.
- A pull says that it breaks something for users.
- A reviewer has asked for changes.

`CheckNotes` accepts them if they name each break with what users have to do about it, and if they belong to this attempt. An agent's text is a draft until then. If the release before this one is `withdrawn`, the notes also say what was wrong with it.

**Anybody with access can edit the notes later.** Every edit makes a new version of them, and verdicts and answers for the old one [no longer count](publication.md#how-long-a-permission-counts). Destinations that have the release already keep their version of the notes (proposed).

### A wrong version

A reviewer can find that the number is wrong, for example because a pull breaks something and doesn't say so. Better notes can't repair that.

The version is inside the artifacts, so only another release helps. From the agent for `notes` comes the name of the pull, with what it should have said. afakt stores this at the pull (proposed), and opens the next release from the same commits or newer ones. That one [replaces the wrong one](index.md#who-opens-a-release), so it doesn't need another request.

No other channel gets the wrong one. If a destination has it already, the notes of the next one say so. Whoever sees harm in it can also request its withdrawal.

## Channels

With each wake, `ReadRelease` lists for every channel of the product which [conditions](../publishing.md#channels) don't hold yet. The workflow gets them, the cheapest first:

| Condition | What the workflow does |
| --- | --- |
| Some time in another channel | Sets a timer |
| A check that passed in an environment | Waits for a wake. The [deployment](../../change-management/environments.md#deployments) there isn't its work |
| A verdict | Opens a [review](../../work-management/workflows/review.md) of the commits and the notes |
| A person's yes | [Asks](../../work-management/workflows/question.md), once every other condition holds. Nobody then decides about a release that isn't going out anyway |

**A channel that offers an app to everybody in a store needs the operator's yes,** even if its settings don't list any condition. Only the operator [can remove that need](../releases.md#who-decides), and leaving the settings empty doesn't.

As soon as a channel has everything, the workflow starts the publication workflow for each destination there. It doesn't wait for other channels. The decision whether the release may go out comes later, [right before the first write](publication.md#conditions-for-the-start).

**After a no, the channel doesn't take this release any more.** The next one asks again, with the earlier answer next to the question.

### Newer releases

A newer release of the same line takes the place of an older one in a channel **once it meets the conditions of that channel itself** (proposed). Before that, the older one goes on.

- **The older one gets nothing new there.** Its review and its question for this channel end as `withdrawn`. A publication that still waits for it ends as `skipped`, or as `published` if people can already get the release at that destination.
- **An attempt that runs can finish.** That includes a review by a store.
- **Another line isn't affected.** 4.9.3 never takes the place of 5.2.1, and the other way around.

If this happens in each of its channels before anybody has the older release, it's `dropped`.

## Drop or withdraw

| When | What's possible |
| --- | --- |
| No destination can have it. There was no [attempt](../publishing.md#attempts) yet, or after the last one, each destination has shown that nothing is there | Dropping it. A request to withdraw it does the same |
| A destination has it, or could have it, because an attempt runs or nobody has looked since | Only a [withdrawal](../publishing.md#withdrawals). The work service refuses to drop it |

An attempt can fail although the destination has the files, and a failure alone isn't enough to drop the release. The rule is the same for a person and for `DropRelease`. Both that and the [start of an attempt](publication.md#conditions-for-the-start) are transactions on the record of the release, so only the first of the two succeeds.

### A withdrawal

With the request, the release is `withdrawn` at once, and has a reason. That already stops every attempt to put it somewhere else, because [no further write](publication.md#before-each-write) gets a permit. The workflow then does this:

1. It starts the publication workflow for each destination that may have the release. If one runs already, it gets a wake. Then each of them [takes the release out](publication.md#withdrawals).
2. `OpenDefects` writes a `defect` for each product whose newest release has the bad code, unless there's one already. That includes the product itself, as long as its branch has the code. Work on them [waits for the operator's yes](index.md#work-items-from-these-workflows), and the withdrawal doesn't.
3. `WarnUsers` adds the reason to the notes in a fixed form, with the versions, the effect, and the way out.

Another release of the factory can contain the withdrawn one, such as an app with the library inside. Its `defect` says so, and the agent that works on it can request a withdrawal there as well. This workflow doesn't. The app may never use the bad part.

### An undone withdrawal

A withdrawal can turn out to be a mistake. The operator can undo it, or a [change](../../change-management/index.md) with its review. The release is `released` again, or `open` if no destination ever had it. The next wake starts this workflow in `offering`.

**Every verdict and every yes from before the withdrawal is void.** The release needs them again for each channel, and otherwise an undo would get around them. If a newer release has taken its place in the meantime, nothing goes out.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadRelease` | Reads the release with its product's settings, artifacts, notes, verdicts, answers, publications, pauses, and the newer releases of its line, all in one transaction | It only reads |
| `CheckCommits` | Says which of the first three [conditions](#proof-for-the-commits) don't hold, and whether a repair has merged | It only reads |
| `StartBuild` | Asks the build system for a build, with the ID of the release and the number of the try as its key | It finds the build with that key |
| `CancelBuild` | Stops a build | It's over already |
| `StoreArtifacts` | Checks the evidence, and stores each artifact with its digest | It finds the same digests |
| `WriteNotes` | Writes the notes from the titles of the pulls | It finds the version that it wrote |
| `CheckNotes` | Checks a draft. Then it stores a version of the notes, or an answer to each finding | It finds the records of that launch |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](index.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `notes` to the release, and the link to the launch | It finds the ID and the link |
| `OpenPublication` | Writes the publication of one destination as `waiting`, before its workflow starts | It finds the publication |
| `DropRelease` | Sets `dropped` with the reason, if [no destination can have the release](#drop-or-withdraw). In the same transaction, it writes the `defect` and opens the next release, if the move and the [start of the product](index.md#who-opens-a-release) call for that | The release is `dropped` already |
| `OpenDefects` | Writes the items after a [withdrawal](#a-withdrawal) | It finds the item for each product |
| `WarnUsers` | Adds the reason of the withdrawal to the notes | It's there already |

## Signals and waits

`wake` is the only signal. The result of a child or an agent comes straight from it. The limits come from [What work waits for](../../work-management/waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A check of a commit | A wake after its result | 1 hour |
| A repair | A wake after its merge | None, because its `defect` has limits of its own |
| The build | A wake from the integration | 1 hour |
| The agent for `notes` | The launch's result | The launch's own time limit |
| A verdict on the release | The end of the review workflow | 1 hour, or 1 day for a person |
| A yes, or another answer | A wake after it | 1 day |
| Time in a channel | Its timer | The condition's own time |
| A check in an environment | A wake after it | 1 day |
| A publication | The end of its workflow | None. It has limits of its own |

After a limit, afakt tells somebody, and the wait goes on. No limit lets a release into a channel.

## Pause, cancel, and failure

The [overview](index.md#pauses-stops-and-cancellation) has the rules for both workflows. For this one:

- **During a pause,** a build that runs can finish, and the workflow stores its artifacts. Withdrawals go on, and new ones can start.
- **After a stop of everything,** a build may still run at the build system. It can't publish anything. Withdrawals wait too, except for those that the operator asks for after that.
- **After a failure,** the next run reads the records and takes the state that follows from them. It finds a build by its key, and an agent by its ID. If that agent's launch still runs, the new run waits for its end.

## Records

| Writes | Never writes |
| --- | --- |
| The artifacts and evidence, from the build | The version, the commits, and the state `withdrawn`, which come from the work service |
| The notes, whoever wrote them | A verdict or an answer |
| Reviews, questions, and publications, when it opens them | The state of a publication, or an attempt |
| The state `dropped`, and the items after a failed build or a withdrawal | The state `released`, which comes from the [publication workflow](publication.md) |
| The agent for `notes`, and the links to its launches | A change, or a deployment |

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A result of the first build arrives after the second has started | One version has two sets of artifacts | `StoreArtifacts` compares the number of the try | Ignore it. Only the newest try counts | 3 × 1 = 3 |
| The build system never reports | The release waits, and later ones of the line too | The build is past its limit | Look at the build system. Tell somebody, and don't start a second build before the first is over | 2 × 2 = 4 |
| A pull breaks something and doesn't say so | Users of a library get a broken build from a small update | The comparison of the interface, or the reviewer if a channel requires one | [Correct the version](#a-wrong-version). If it's out already, withdraw it | 3 × 3 = 9, critical |
| The notes contain a secret from the text of a pull | Everybody can read it | `CheckNotes` searches for secrets, as the checks of a commit do | Refuse the notes, and tell the operator. Only a new secret helps | 4 × 1 = 4, critical |
| The release never meets a condition of a channel, for example because it failed in the test environment | The release waits | The wait is past its limit | Tell somebody. A newer release takes its place | 1 × 3 = 3 |
| The server ends between the withdrawal and the first publication workflow | A bad release stays out | The look at everything that isn't settled | Start the workflow, which starts in `withdrawing` | 3 × 1 = 3 |

## Open questions

1. **Does an edit to the notes need another yes?** The proposal is yes. The notes are a part of what the operator agreed to, and an agent could otherwise change them afterward.
2. **Does the first try of a failed build show anywhere?** The proposal is only at the release. A build that often needs its second try is a case for a [problem](../../problem-management/index.md).
