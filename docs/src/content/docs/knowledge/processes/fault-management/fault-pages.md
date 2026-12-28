---
type: Guide
title: How to write a fault page
description: The fields, sections, and scores of a page that describes one failure condition.
x-afakt-id: 01mag2b39rfehbnqdhpwjfbttq
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:18:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 3
---

# How to write a fault page

Each fault has one page in [the faults folder](/knowledge/engineering/faults/). These are the rules for it.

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

Running out of something that afakt doesn't limit, such as the Mac's memory, is a fault. Running out of something that afakt limits itself, such as the number of commands at once, isn't, even if it has serious effects. A limit that a person learns about goes on the manual page of the command. One that nobody notices becomes an issue.

## One page for each condition

Conditions share a page if a person sees the same thing and does the same thing about it. Otherwise each one gets its own. A database that refuses the server and one that never answers are two pages: one gives an error, and the other looks like a slow start.

If one condition can set off another, give each a page and link them with `can-cause`.

A step that fails because of such a condition isn't a condition of its own. One example is a status that afakt can't save because the disk is full. It belongs under Effect or Detection on the page about the full disk.

The filename says what the condition is, such as `mac-disk-full`, and not what afakt gets wrong.

**The filename is also a name in the code.** The build makes a Go name from each page that isn't retired, such as `faults.MacDiskFull`. After you rename or retire a page, Go code with the old name doesn't compile. Change that code in the same pull request. Bazel makes the names again by itself. For an editor or another Go tool, run `bazel run //internal/support/faults:generate`.

## Fields

These come on top of the fields that each page in the knowledge base has. The schema in `docs/cue/fault.cue` checks them.

| Field | Contents |
| --- | --- |
| `x-afakt-fault-status` | `wip`, `draft`, `approved`, or `retired`. Retire a fault only when the condition can't happen anymore, such as when afakt stops using a service. Good handling isn't a reason. |
| `x-afakt-fault-step` | The step that fails, such as `fetch` or `boot` |
| `x-afakt-fault-dormant` | `true` if the code is in place but nothing in afakt starts it yet. Leave it out otherwise. |
| `x-afakt-fault-leads-to` | The worst [outcome](#outcomes) |
| `x-afakt-fault-response` | The [response](#responses), which is what afakt does about it today |
| `x-afakt-fault-severity`, `x-afakt-fault-probability` | The [scores](#scores), from 1 to 4 |
| `x-afakt-fault-criticality` | Severity times probability. The schema refuses another value. |
| `x-afakt-fault-evidence` | The proof that it can happen: `observed` in use, `reproduced` on purpose, `read-in-code`, or `assumed`. `reproduced` counts only for the commit that the page records. If the causes have different proof, use the strongest. Say under Cause which one it's for, and at which commit. If the evidence comes from more than one test or commit, say which claim each one supports. |
| `x-afakt-tests` | Tests in the repository that cause the fault. `shows` says what the test used: `stand-in`, `real-guest`, `real-service`, or `manual`. An empty list is a gap. |
| `x-afakt-code` | The files and functions where it happens |
| `x-afakt-relations` | `handled-by` names the [system](#the-system) that handles the fault, by its file in `docs/src/systems/`. `can-cause` lists the faults that this one can set off, and it's optional. |

## The system

A fault belongs to the system whose code gives the [response](#responses), or would have to if the response is `none`. If more than one does, choose the lowest system that contains them all.

- **Inside afakt:** when a [supervisor crashes](../../engineering/faults/supervisor-crash.md), `exec`, `shell`, and `delete` have to deal with it. The fault belongs to the workload commands, and not to the supervisor.
- **Outside afakt:** when [the Mac's disk fills up](../../engineering/faults/mac-disk-full.md), `create` refuses to start, and a running supervisor could warn. Only afakt as a whole contains both.

Leave out a system that only passes on an error. Leave out code that nothing starts yet too, unless the fault is dormant.

Is the system missing? Use an existing file in `docs/src/systems/` as a guide. Give the new system its own `x-afakt-id`, a title, a description, and a status. Set `type` to `System` and use `part-of` to name its parent.

## Outcomes

Each outcome is one of afakt's duties going wrong, such as keeping someone's work or cleaning up. If a fault leads to more than one, choose the worst.

| Outcome | Meaning |
| --- | --- |
| `work-lost` | Someone loses files or running work |
| `exposed` | Someone gets a credential or data that they shouldn't have |
| `service-down` | The server or a worker isn't doing its job |
| `cannot-start` | A workload doesn't start |
| `work-blocked` | Nobody can use a running workload, or it's too slow |
| `wrong-answer` | afakt gives a wrong or missing answer, or a program that relies on it does |
| `not-cleaned-up` | Something remains that should end |
| `cannot-stop` | afakt has no way to stop something, or stopping it fails |
| `computer-affected` | Other programs on the computer slow down, fail, or run out of space |

## Responses

The response is what the National Aeronautics and Space Administration calls a failure response ([2](#sources)). It says what happens now, not what should happen. When the handling changes, change it in the same pull request. If commands handle a fault in different ways, use the most common one and explain the rest in the text.

| Response | What afakt does today |
| --- | --- |
| `recover` | Puts it right by itself, and work goes on |
| `retry` | Tries again for a while, then gives up |
| `stop` | Shuts something down on purpose |
| `fail` | Reports an error, and leaves the rest to a person or an agent |
| `panic` | Crashes |
| `none` | Doesn't notice, or doesn't do anything about it |

## Scores

The scores follow the space industry's standard for failure analysis, ECSS-Q-ST-30-02C from the European Cooperation for Space Standardization (ECSS) ([1](#sources)). It lets each project say what the severities mean, and judge the probability when it has no failure data. Both tables have afakt's own descriptions.

| Severity | Name in the standard | The worst realistic harm |
| --- | --- | --- |
| 4 | Catastrophic | Someone loses work, or data gets out |
| 3 | Critical | A person has to repair something |
| 2 | Major | Work stops until a person acts, or gets much slower, without loss in either case |
| 1 | Negligible | A delay, a leftover, or less |

| Probability | Name in the standard | How often it happens in ordinary use |
| --- | --- | --- |
| 4 | Probable | Again and again, or always in a known situation |
| 3 | Occasional | It has happened, or somebody expects it from time to time |
| 2 | Remote | It could happen, but nobody has seen it in use |
| 1 | Extremely remote | Only after something unusual, such as a failing disk, or a guard with a test prevents it |

- **Severity** comes from the harm alone. A guard doesn't lower it. Lost files or lost running work is 4. A result that someone gets again by repeating one run or one command is 3.
- **Probability** is the same on each page with the same cause, so look for one first. It's 2 when nobody knows. Say on the page that it's a guess. Causing a fault on purpose shows that it can happen, not how often.

**Criticality** is severity times probability, from 1 to 16. A fault is critical if its severity is 4 or its criticality is 6 or more. After the number, the tables say so.

Detection has no score, because the standard scores it only for processes such as assembly. The page still says what shows the fault.

## Sections

The first paragraph says what the condition is. These sections follow, in this order:

1. **Effect:** the harm, and the reason for the severity.
2. **Cause:** how it happens, and the reason for the probability.
3. **Prevention:** what stops it from happening today.
4. **Detection:** what shows that it happened, today. What afakt does next belongs under Handling. The search on [the index](/knowledge/engineering/faults/) reads Effect and Detection, so that someone can find the fault by its error message. Quote the fixed part of the message here word for word, in code marks inside a sentence, because the search skips blocks of code and the other sections. Leave out what changes, such as names and paths. If a wrapped error becomes one line, quote the part that's typical for this fault. A line that someone pastes finds the page by the longest quoted message in it, so quote the most specific fixed part of each one. Code marks count as a message if the text has a space, a colon, or a hyphen, or is `Killed` or `timeout`. A name that starts with `afakt-`, an option, and a command with an option don't count. If there's no message, start with “None”, and say what a person notices.
5. **Handling,** with three parts:
   - **What afakt does** today.
   - **What to do:** the steps for a person or an agent, today. If a step stops or deletes something, say so before the step.
   - **Not built yet:** the handling that's missing. Start with “The plan” if a design or an issue has it, and “Nobody has decided” if not. Write “Nothing.” if today's handling is good enough.

Don't link an issue or a pull request from the page. They close, and the fault stays. The issue links to the page.

A test that you wrote only to trigger the fault doesn't go in `x-afakt-tests`, because nobody can run it later. Describe it under Cause, with its result.

## The table

The table at the top of each page repeats the fields. When you change a field, change the table too. `//docs:faults_test` fails if they differ, and prints the row that it wants. The site makes [the index](/knowledge/engineering/faults/) and the lists on the system pages from the fields, so you don't edit those.

## Approve a page

**Approved means that the page is right about what afakt does today.** It doesn't mean that the handling is good enough, or built. If afakt doesn't notice a fault, a page that says so is right. A probability can be a guess if the page calls it one, and a missing test isn't a reason to refuse.

An agent that didn't write or correct the page does this. The maintainer can do it too.

1. Follow the condition through the code on `main`, starting from `x-afakt-code`.
2. Compare what someone would act on: the messages, commands, limits, tests, the system, the response, and the steps under What to do. You don't have to repeat a trial that the page records.
3. Leave the page a `draft` if someone who follows it would do the wrong thing or miss it in a search, or if a field is wrong. Otherwise, set the status to `approved`.
4. In the pull request, say which commit you compared the page with.

If a later change only moves code or a test, correct the path or the name, and keep the status. If a change alters what the page says about afakt, set the page back to `draft` in the same pull request. A fix to spelling doesn't need that.

## Sources

1. European Cooperation for Space Standardization. *Space product assurance: Failure modes, effects (and criticality) analysis (FMEA/FMECA)*. [ECSS-Q-ST-30-02C](https://ecss.nl/standard/ecss-q-st-30-02c-failure-modes-effects-and-criticality-analysis-fmeafmeca/), March 6, 2009. Clause 4.2 covers severity, 5.2 covers probability and criticality, and 5.3 says which items are critical.
2. National Aeronautics and Space Administration. *Fault Management Handbook*. [NASA-HDBK-1002, Draft 2](https://www.nasa.gov/wp-content/uploads/2015/04/636372main_NASA-HDBK-1002_Draft.pdf), April 2, 2012. See “Failure Response” in the definitions.
