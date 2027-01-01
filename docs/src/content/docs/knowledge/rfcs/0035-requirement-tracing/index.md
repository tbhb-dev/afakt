---
type: RFC
title: Trace requirements to tests
description: Proposes test tags that let afakt find what checks a requirement and tell reviewers when either side changes.
x-afakt-id: 01mb99svrmf0yrmyq8xfrhqhhy
x-afakt-label: RFC-0035
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [knowledge-base, requirements, testing]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trace requirements to tests

## Problem

Requirements list their checks. Reviewers need the tests for those checks, and they need to know when either side changes.

Makers may refresh hashes without reading both sides. This is the main risk, and no automated check can observe it. In a [sample of 200 merged pull requests](requirements.md#go-test-edits), 97 changed an existing Go test body, at about six bodies per affected pull request. The proposed pilot counts pairs per change and measures time spent reading and confirming. Independent reviewers record confirmations they disagree with and harmless edits that required confirmation.

## Proposal

### Editing a tagged test

A pair links a test to a requirement's check. After an edit, the check prints the affected pair. Read both sides. Run `af kb confirm` to update the tag or write the first one. Reviewer and fixer briefs still include the pair after confirmation.

Only a new or changed test with an unconfirmed pair fails the trace check. Requirement edits alone can leave unconfirmed pairs on the requirement page for the author to resolve. Removing a tag from an edited test bypasses the gate for that pair. The reviewer judges the removal from the check and brief.

### Finding tests and evidence

Follow recorded links from the need or other origin to its requirement and describing pages, then from each check to its tests. A page's existing paths can lead to code. Page and record links use relative targets in `x-afakt-relations`. Code tags and requiring every change to name a requirement are outside this proposal.

A current tag shows that somebody confirmed the link. Passing evidence also needs a recorded run on the required platform for the confirmed versions. A skip supplies no evidence, and a pass covers only what the test exercised. [Verifications in work management](../../engineering/architecture/work-management/requirements.md#verifications)

## Decided

- Design test tags now. Storage of test run results waits for the server.
- A change on either side leaves the pair unconfirmed. A tag contains both hashes, and any number of tests can tag the same check.
- The reviewer and fixer briefs automatically list every affected pair. The hook lists pairs, and a separate command confirms them.

## Decisions to make

**Proposed** recommendations

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Where to put the two hashes | Keep both in one comment above the test so a move can preserve the link. | Store them in a separate file. | Source comments become wider, and a test for two checks needs two lines. |
| Hash length | Use 16 hexadecimal digits from each SHA-256 digest. | Use full digests. | A shorter hash can miss a change that a full digest would catch, and the longest line still exceeds Python's limit. |
| Who confirms | Let makers confirm after reading both sides. Independent reviewers judge the claim. | Have reviewers confirm. | A maker can refresh the hashes without reading, and the check can pass. |
| What blocks | Fail only for new or changed tests with unconfirmed pairs. Report other trace findings as advice. | Block every unconfirmed pair. | An unconfirmed pair can persist if nobody edits the test. |
| Removals | List removed pairs for review with no automatic block. | Require a Git trailer to acknowledge removal. | A maker can delete the tag of an edited test and bypass the gate for that pair. The reviewer has to catch the removal. |
| When the hook runs | Report before a push so the list describes the commits the maker pushes. | Use a commit hook. | The maker gets feedback later, and CI still has to check the submitted change. |
| Pilot scope | Start with Go and tag tests as people read them for other work. | Tag existing tests across languages up front. | Other languages wait, and coverage depends on how often people revisit existing tests. |

## Pages

- [Tags and checks](tags.md)
- [Changes and briefs](changes.md)
- [Research and requirements](requirements.md)

Build after approval. As the changes take effect, document tagging and repair in the requirements procedure, commands in the command reference, and evidence in the work management architecture. Then archive the RFC.
