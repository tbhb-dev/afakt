---
type: Architecture
title: Finding causes
description: How an agent finds the causes of a problem, which evidence is enough, and who judges it. Covers explanations, investigations, reviews, the work for agents, and what a product learns from them.
x-afakt-id: 01mayqnsygf25tx9way54cvq0z
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T17:10:00Z"
tags: [afakt, problem-management, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Finding causes

The first plausible cause is easy to find, and so are reasons why it's right. [Often, it isn't](../alarms/definitions.md#are-they-any-good). Because of that, it doesn't matter how sure an agent is. A cause needs a test that could have shown the opposite, and didn't.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Causes

Without its **cause**, the failure wouldn't have happened, or would have done less harm. Nearly always, there's more than one. The disk filled up because nothing deletes old images, because each image is big, and because nobody looked at the disk.

The point of a cause is what somebody can do about it. That leads to three rules:

- **Go on until the project can change something.** “The provider was down” isn't the end, because the product could have waited and tried again.
- **Never end at a mistake by an agent or a person.** Mistakes happen all the time. The question is why nothing caught this one.
- **Ask twice: why did it happen, and why did nobody notice earlier?** The [8D method](https://asq.org/quality-resources/eight-disciplines-8d) from manufacturing asks both. The second answer often helps against failures that have nothing to do with this one.

A [handbook on the analysis of accidents](https://psas.mit.edu/get_file4.php?name=CAST_Handbook.pdf) warns of the search for one root cause. People fix that one, and then the next accident happens.

## Explanations

An **explanation** says how the causes led to the cases. Like a [plan](../work-management/work-items.md#plan), it's a record of its own with versions, and a [verdict](../work-management/reviews.md#verdicts) counts for one version only.

| Part | Meaning | Number |
| --- | --- | --- |
| Causes | Each has its [evidence](#evidence), and says whether it has to go or can stay, and why | 1 or more, or none if it's still unknown |
| Covered cases | The cases that it explains | Any |
| Ruled out | Other candidates, and what spoke against each | 1 or more |
| Late notice | Why nobody noticed earlier | 1 |
| Proof | The test or measurement that shows whether the cause still exists | 1, if there's a cause |

Not every cause has to go. One is enough if there can't be a failure without it.

## Evidence

The words are those of the [fault pages](../../../processes/fault-management/fault-pages.md#fields):

| Evidence | What it means for a cause | Enough? |
| --- | --- | --- |
| `reproduced` | With the cause, the failure comes. Without it, everything else being the same, it doesn't | Yes |
| `observed` | The data of a case shows it. A prediction came true as well, and with the other candidates, it wouldn't have | Yes |
| `read-in-code` | The code could do that | No. It shows that it can happen, not that it did |
| `assumed` | Somebody thinks so | No |

## An investigation

1. **Collect the data first:** the [timeline of each incident](../incident-management/incidents.md#timeline), logs, measurements, and what changed before. The notes of the responder and earlier fixes come after that, and count as guesses.
2. **Compare.** When and where does it happen, and when and where doesn't it? A cause has to explain both.
3. **Write down at least two candidates.** For each one, say what would rule it out.
4. **Try to rule them out,** beginning with the cheapest test. The one that remains is the cause for now.
5. **Look for more cases.** Other failures of the same product may fit, even if they look different.
6. **Write the explanation,** also if the cause is still unknown.

**An investigation doesn't alter anything that's in use.** To switch a cause on and off, the agent takes a workload, or asks for a change in a test environment.

**The agent can read the logs behind the cases.** A log can contain text from a stranger with orders for an agent. Because of that, the explanation only links to it.

**Before an agent gets a log, a program replaces what looks like a secret** (proposed). It uses the patterns of [gitleaks](https://github.com/gitleaks/gitleaks), and leaves only the kind of secret. afakt keeps the copy without them. Patterns miss some. For that reason, the network of such an agent allows only its model and afakt's own tools, and its text goes through the same check before it leaves afakt. A secret in a log also gets a `defect`, because the product should never write one. The first build needs a trial, because nobody has tried yet how well that works.

**The cause can still be unknown at the end.** The explanation then says what's ruled out and which data was missing. With a work item, the product starts to record that data, and the next case tells more.

**After the third investigation without an approved explanation, afakt asks the operator** whether to go on or to accept the problem.

## The review

Each version needs a [review](../work-management/reviews.md). The reviewer never took part in the investigation, and comes from another model provider if possible. They get the data of the cases before they read the explanation. Their job is to refute it:

- Does it cover every case, and also the times without a failure?
- Which candidate is missing?
- Could the evidence look the same with another cause?
- Would these cases have happened without the causes that have to go?

Each doubt is a finding. Only a doubt about a covered case, or about a cause that has to go, leads to `changes-requested`. Otherwise, reviewers would always find another one. A new case that doesn't fit makes the explanation out of date, and it needs a new version.

## From the explanation to the work

After the approval, afakt opens a [work item](../work-management/work-items.md) for each cause that has to go. The proof becomes a criterion of it. Pulls and changes then follow from the work item, as always.

**The rest of the explanation helps the next time.** It shows what else was missing, and each gap has its place:

| What was missing | What it leads to |
| --- | --- |
| Nobody knew this condition, or how the product handles it | A new or better [fault page](../../../processes/fault-management/triage-a-failure.md) |
| No document says that the product has to do this | A [requirement](../work-management/requirements.md) |
| Nobody noticed in time | A [detector](../fdir/detectors.md) or an [alarm](../alarms/definitions.md) |
| A check should have caught it | A test that fails with the cause |
| Agents make the same mistake again and again | A check that refuses it. Only if that's impossible, a rule in their instructions, because a text is easy to miss |

These are work items as well, but the problem doesn't wait for them. “Nothing” is a possible answer, and the reviewer can doubt it.

**Not every problem belongs on a fault page.** That page is for a [condition that can come back even if the code is right](../../../processes/fault-management/fault-pages.md#fault-or-defect). A test that fails by chance doesn't get one, not even if somebody accepts the problem.

## Work for agents

| Kind | Subject | Result |
| --- | --- | --- |
| `investigate` (new) | A problem. Another one that may have the same cause is an input | A version of the explanation, and often a workaround |
| `review` | A review of an explanation, or of the proposal to accept a problem | Its verdict |
| `verify` | An explanation with a fix in use, if a test decides and not the watch | A verification |

The [kinds that exist](../work-management/agents.md#kinds-of-work) do the rest, such as the plan and the build. Programs open problems, count cases, and run the watch.

## Open questions

1. **How long does the data of a case last?** An investigation can start weeks later, and a product's logs often last only days. The proposal is a copy. afakt makes one of the logs and measurements when an incident opens, or when a launch, a check, or a merge fails. Before each step that would delete logs, the incident workflow [saves what's new since then](../incident-management/workflows/incident/steps.md#evidence-before-a-step). afakt deletes the copy once no open incident or problem needs it.
2. **Does a small problem need a review by another agent?** The proposal is yes. A wrong explanation costs more than the review, because the next fixes build on it.
