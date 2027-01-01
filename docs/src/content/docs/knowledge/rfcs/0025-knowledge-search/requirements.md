---
type: RFC Page
title: Requirements for the knowledge base
description: Proposes a system for the knowledge base and draft requirements for finding, freshness, tracing, safety and cost, with a way to show that each is met.
x-afakt-id: 01mb799kxse08v0nqjwxt6pnq3
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T00:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, requirements]
sidebar: {label: Requirements, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Requirements for the knowledge base

Today the knowledge base has neither a system nor a requirement of its own. This page proposes both as text only.

## The system

| Value | Proposed |
| --- | --- |
| Name | knowledge base |
| Description | Keeps the pages, records, and code links that agents work from, and answers what binds a piece of work. |
| Parent | afakt |

The parent is afakt as a whole, because `af` answers in a worktree without a server, and the server keeps the central index.

## Draft requirements

Each starts as a draft, and numbers such as speed come only from a trial. The second column gives the need from `docs/src/needs/`, and the third describes one test.

<!-- vale write-good.TooWordy = NO -->

### Finding

| Requirement | Comes from | What shows it |
| --- | --- | --- |
| When somebody asks what binds the files or records that they name, the knowledge base shall return each binding page that recorded links lead to. | Agents have what they need | For sample data with each kind of link, every binding page is in the answer, even when the answer is over its size limit. |
| If the knowledge base leaves something that it found out of an answer, the knowledge base shall name it with the reason. | Agents have what they need | An answer over its size limit lists each item that it left out, and why. |
| The knowledge base shall give with each result its source and commit, plus the reason for the pick. | Finished work is right | Every item of an answer shows these, with a mark on any uncommitted file, and the source at a named commit has the quoted text. |
| When the knowledge base gets the same question at the same commit with the same index, the knowledge base shall give the same answer. | Finished work is right | Running twice with the same inputs gives identical records of the answer. |

### Freshness

| Requirement | Comes from | What shows it |
| --- | --- | --- |
| When a worktree has changes that aren't committed, the knowledge base shall use them in a search of that worktree. | Agents have what they need | On Linux, macOS and Windows, a page that's added, changed, renamed or deleted without a commit shows that way in the answer. |
| If part of the index is older than the commit in question, the knowledge base shall name that part in the answer. | Agents have what they need | With embeddings behind, the answer says which sections have none. |
| If semantic search isn't available, the knowledge base shall answer from links and text and say so. | Keeps running | With the embedding service stopped, or with vectors of another model, search still answers. The answer gives the reason. |

### Tracing

| Requirement | Comes from | What shows it |
| --- | --- | --- |
| When somebody asks about a requirement, the knowledge base shall return its origin, pages, code, and tests, and mark each step without a link. | Finished work is right | For a requirement with one check that has no test, the answer shows the other steps and marks that one as a gap. |
| If a test's tag points to a requirement or a check that doesn't exist, the knowledge base shall fail the check of the change. | Finished work is right | The check fails and names the file and the tag. |
| When a requirement's text changes, the knowledge base shall show its recorded checks as unconfirmed until somebody confirms them. | Finished work is right | After an edit of the sentence, each tag of the requirement shows as unconfirmed until somebody updates it. |
| When a model suggests a link, the knowledge base shall count it only after somebody confirms it. | Finished work is right | A suggested link shows in the report of suggestions, and no trace uses it. |

### Safety and cost

| Requirement | Comes from | What shows it |
| --- | --- | --- |
| When a caller asks for text, the knowledge base shall return text only from repositories that the caller may read. | Agents work unattended without risk | A caller without read access to a repository gets a refusal, and learns nothing about what it holds. |
| When the knowledge base passes text from pages or code to an agent, the knowledge base shall mark it as quoted material and not as instructions. | Agents work unattended without risk | Every such piece of text is inside the mark, including text that imitates the mark. |
| Where the operator sets a memory limit, the knowledge base shall keep its services within it. | Desktop and commodity compute | With the largest test repository under load, every service stays under the limit. |

<!-- vale write-good.TooWordy = YES -->

Marking text as quoted material reduces the risk that an agent follows instructions in it. It doesn't remove it. The 8 GB limit on the virtual machine for the embedding model is already decided.

## A rule, not a requirement

A change to how the knowledge base finds or shows results gets a comparison with the current version in the [harness](evals.md) before it goes in. That binds the people and agents who build afakt, and a user of afakt wouldn't notice if somebody skipped it. The procedure for requirements says that such a thing goes on a standards page. **Recommendation:** a rule in `docs/src/rules/engineering/`, with the way to run the comparison on the page of the [knowledge management](../../processes/knowledge-management/index.md) process.
