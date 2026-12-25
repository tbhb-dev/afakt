---
type: Procedure
title: Analyze a change
description: How to find the failure conditions that a change has to handle, and record them as fault pages.
x-afakt-id: 01mag2b34fe8nb1rgf5gc9xzpe
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:18:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 1
---

# Analyze a change

This finds the failure conditions that a feature can meet, and how it handles each one. It's part of [fault management](index.md).

## When to use it

- You're adding a feature that stores data or depends on another program.
- You're changing what happens when something goes wrong.
- A part of afakt has no fault pages yet, such as a feature that merged without an analysis.

Use something else in these cases:

- **Something already failed.** Use [Triage a failure](triage-a-failure.md).
- **You're looking for ways to attack afakt.** That's the threat model.
- **The change can't alter what afakt does,** such as a fix to a comment. You don't need an analysis.

## What you need

- The code, at a commit that you write down. If the change merged earlier, compare its merge commit with that commit's first parent: `git diff COMMIT^1 COMMIT`.
- [How to write a fault page](fault-pages.md). It explains the fields and the scores.
- The [fault pages](/knowledge/engineering/faults/) that exist.

## Steps

### Find what can go wrong

1. Work out which code runs. Follow the callers up from the code to the command or timer that starts it.
   - **It runs today:** analyze it.
   - **It's in place, but nothing starts it yet:** analyze it, and set `x-afakt-fault-dormant` on its pages.
   - **Only tests or a development setting use it:** leave it out, and say so.
   - **Other features use it too:** analyze only what it does for yours. Where a fault page covers it already, add what's different for your feature.
2. List the steps that the code goes through, in order. For something that keeps running, add each thing that it depends on while it runs.
3. List every limit in the code: times, counts, and sizes. One limit can affect more than one step, which makes it easy to miss when you only go step by step.
4. Ask the [questions](#questions-to-ask) about each step and each limit. Keep a table with one row for each, and note which questions found something.
5. Write down the condition behind each finding. That's what happened around the code, such as a database that's down. What the code got wrong isn't a condition, such as an error that hides the reason.

### Check what you found

6. Trigger each fault that you can trigger within minutes. Always trigger one that can lose work or expose data. Use the real program with temporary folders if you can. Otherwise, write a small test with a stand-in, but keep in mind that a stand-in behaves the way its author expected and can hide a fault.
7. Use the feature the way a person would, with the real program. Interrupt it with Ctrl-C, close its terminal, and run it twice at once. If you can't run it, say in the pull request that nobody has tried this.
8. Write down which parts you triggered and which you only read in the code.
9. Read the tests for each step. Note the ones that cause a fault, and whether they use a stand-in or the real thing.

### Record it

10. Sort each finding with [the table of findings](fault-pages.md#fault-or-defect). A condition that afakt handles well is still a fault, so keep it. Then group the faults into [one page for each condition](fault-pages.md#one-page-for-each-condition).
11. Search the fault pages for each one. If a page covers it, add your cause to that page.
12. Search the open issues and the open pull requests, once each. Read the pull requests that change the same files, because a title doesn't say everything that a fix covers.
13. Write a page for each new fault. Give it [its system](fault-pages.md#the-system), and the response and the scores that are true now. Missing handling goes under Not built yet. Look in the design first, and don't make up a plan.
14. File a defect for each thing that's wrong in the code. If it's about a fault, link the fault's page from the issue. If GitHub refuses the issue, put its title and text in the pull request, and ask the reviewer to file it.
15. Check the pages. Put them in the same pull request as the change, or in one of their own if there's no change.

## Done when

- The pull request has the table of steps and limits, the commit that you read, and the parts that you didn't cover. They go under Verification.
- Each page passes the schema, and the files, functions, and tests on it exist.
- Each page says what you triggered and what you only read.
- Each page says what afakt does, what a person or agent should do, and what isn't built yet.
- Each critical fault has a test, or an issue to write one.

## When to stop and ask

- **You found a way to lose work or expose data and nobody is fixing it.** Tell the maintainer as soon as you've triggered it, or read every step of it. Say which. Don't wait for the end of the analysis. If you can't reach anyone, put a way to lose work at the top of the pull request. A way to expose data never goes there, because the pull request is public. Report it as a security problem.
- **The fix would change the purpose of the feature.** Ask the maintainer. Read the design first, because it may already have the answer.
- **You'd need a real host or an outage to trigger it.** Ask before you cause one.
- **The fault is in code that someone else is analyzing.** Agree on who writes the page.

## Questions to ask

What happens if it:

1. never happens?
2. happens, but the reply doesn't arrive?
3. happens twice, or after a delete?
4. comes from something that has a replacement by now?
5. runs together with its opposite, such as a stop during a create?
6. is late, or hangs?
7. crashes halfway through?
8. says that it worked when it didn't?
9. needs something that's down, slow, out of date, full, or expired?
10. gets too much input, or input that's broken or hostile?
11. runs for hours, or a thousand times? What does it leave running or stored?
12. fails, and then the cause goes away? Does it recover?
13. fails, and someone follows the error message? Does it lead them to the right fix?
