---
type: Rules
title: How to write a fault page
description: The fields, sections, and scores of a page that describes one failure condition.
x-afakt-id: 01mag2b39rfehbnqdhpwjfbttq
x-afakt-rules-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:45:44Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 3
---

# How to write a fault page

Each fault has one page in [the faults folder](../../engineering/faults/index.md). These are the rules for it.

## Fault or defect

**A fault is a known failure condition.** People have to know about it and how to handle it. It isn't necessarily a defect, and it may never go away.

To tell, ask: could this still happen if afakt's code did what its authors meant?

| Finding | Example | Where it goes |
| --- | --- | --- |
| **A fault:** yes, it could | The Mac's disk fills up | A fault page, also if afakt handles it well |
| **A defect:** no, only the code is wrong | A command gets a changed argument | An issue |
| **Poor handling of a fault** | The database is down, and the error doesn't say so | The fault's page, under Detection or Handling, and an issue |
| **A limit that afakt enforces and reports** | afakt refuses a command that's too long | The manual |
| **A limit that afakt enforces and doesn't report** | `exec` fails at a limit without a reason | An issue |

Running out of something that afakt doesn't limit, such as the Mac's memory, is a fault.

## One page for each condition

Conditions share a page if a person sees the same thing and does the same thing about it. Otherwise each one gets its own. A database that refuses the server and one that never answers are two pages: one gives an error, and the other looks like a slow start.

If one condition can set off another, give each a page and link them with `can-cause`.

The filename says what the condition is, such as `mac-disk-full`, and not what afakt gets wrong.

## Fields

These come on top of the fields that each page in the knowledge base has. The schema in `docs/cue/fault.cue` checks them.

| Field | Contents |
| --- | --- |
| `x-afakt-fault-status` | `wip`, `draft`, `approved`, or `retired`. Retire a fault only when the condition can't happen anymore, such as when afakt stops using a service. Good handling isn't a reason. |
| `x-afakt-fault-area` | `workloads`, `launches`, `llm-gateway`, `workers`, or `server` |
| `x-afakt-fault-step` | The step that fails, such as `fetch` or `boot` |
| `x-afakt-fault-dormant` | `true` if the code is in place but nothing in afakt starts it yet. Leave it out otherwise. |
| `x-afakt-fault-leads-to` | The worst [outcome](#outcomes) |
| `x-afakt-fault-disposition` | The [disposition](#dispositions), which is what afakt does about it today |
| `x-afakt-fault-severity`, `x-afakt-fault-occurrence`, `x-afakt-fault-detection` | The [scores](#scores), from 1 to 5 |
| `x-afakt-fault-priority` | `high`, `medium`, or `low`. The scores decide it, and the schema refuses another value. |
| `x-afakt-fault-evidence` | The proof that it can happen: `observed` in use, `reproduced` on purpose, `read-in-code`, or `assumed` |
| `x-afakt-tests` | Tests in the repository that cause the fault. `shows` says what the test used: `stand-in`, `real-guest`, `real-service`, or `manual`. An empty list is a gap. |
| `x-afakt-code` | The files and functions where it happens |
| `x-afakt-relations` | `can-cause` lists the faults that this one can set off. Optional. |

## Outcomes

Each outcome is one of afakt's duties going wrong, such as keeping someone's work or cleaning up.

| Outcome | Meaning |
| --- | --- |
| `work-lost` | Someone loses files or running work |
| `exposed` | Someone gets a credential or data that they shouldn't have |
| `service-down` | The server or a worker isn't doing its job |
| `cannot-start` | A workload doesn't start |
| `work-blocked` | Nobody can use a running workload, or it's too slow |
| `wrong-answer` | afakt gives a wrong or missing answer, or a program that relies on it does |
| `not-cleaned-up` | Something remains that should end |

## Dispositions

A disposition says what happens now, not what should happen. When the handling changes, change it in the same pull request. If commands handle a fault in different ways, use the most common one and explain the rest in the text.

| Disposition | What afakt does today |
| --- | --- |
| `recover` | Puts it right by itself, and work goes on |
| `retry` | Tries again for a while, then gives up |
| `stop` | Shuts something down on purpose |
| `fail` | Reports an error, and leaves the rest to a person or an agent |
| `panic` | Crashes |
| `ignore` | Doesn't notice, or doesn't do anything about it |

## Scores

| Score | Severity: the worst realistic harm | Occurrence: how often the cause happens | Detection: when someone finds out |
| --- | --- | --- | --- |
| 5 | Someone loses work, or data gets out | Weekly or more, or always under a known load | Never, or only by chance |
| 4 | A person has to repair something | In the last month | Only in a check by hand |
| 3 | Work stops until a person acts, and the data is intact | Once, or nobody knows | Within an hour |
| 2 | A delay, and afakt recovers by itself | Possible, but afakt prevents the usual cause | Within minutes, or the command reports it at once |
| 1 | A line in a log | A guard rules it out | Before it does any harm |

- **Severity** comes from the harm alone. A guard doesn't lower it.
- **Occurrence** is for ordinary use. Only a guard that has a test brings it under 3.
- **Detection** counts only signals that exist today.

The priority follows from the scores:

- **High:** severity is 5. It's also high if severity is 4 and one of the other two is 3 or more, or if both of the other two are 4 or more.
- **Medium:** severity is 3 or more, and one of the other two is 3 or more.
- **Low:** everything else.

## Sections

The first paragraph says what the condition is. These sections follow, in this order:

1. **Effect:** the harm, and the reason for the severity.
2. **Cause:** how it happens, and the reason for the occurrence.
3. **Prevention:** what stops it from happening today.
4. **Detection:** what shows that it happened, today.
5. **Handling,** with three parts:
   - **What afakt does** today.
   - **What to do:** the steps for a person or an agent, today.
   - **Not built yet:** the handling that's missing. Start with "The plan" if a design or an issue has it, and "Nobody has decided" if not. Write "Nothing." if today's handling is good enough.

Don't link an issue or a pull request from the page. They close, and the fault stays. The issue links to the page.

A test that you wrote only to trigger the fault doesn't go in `x-afakt-tests`, because nobody can run it later. Describe it under Cause, with its result.

## The tables

The table at the top of each page repeats the fields, and [the index](../../engineering/faults/index.md) lists every fault with some of them. When you change a field, change the tables too. `//docs:faults_test` fails if they differ, and prints the row that it wants.
