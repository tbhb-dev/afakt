---
type: Procedure
title: Triage a failure
description: How to tell a defect from a fault after a failure, and update the fault's page.
x-afakt-id: 01mag2b37efrbbz93nkt9w93bd
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T05:35:24Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 2
---

# Triage a failure

When something goes wrong, there are two possible reasons: afakt's code is wrong, or it met a condition that it has to handle. It can also be both. This procedure tells you which. It's part of [fault management](index.md).

## When to use it

- Someone files a defect.
- afakt fails in use, or in a run on a real machine.

Use something else in these cases:

- **An alarm went off, or something is down now.** Restore service first, with the alarm's own response. Then come back here.
- **A test fails on a branch that hasn't merged.** Fix the branch.
- **You're building something new.** Use [Analyze a change](analyze-a-change.md).

## What you need

- The bug report with its comments, because the evidence may be in one. It needs the version or commit of afakt. If that's missing and nobody knows it, check main. Write in the issue that the version is missing and that you checked main.
- The [fault pages](/knowledge/engineering/faults/).

## Steps

If GitHub refuses your note at any step, put its text in the pull request and ask the reviewer to post it, or send it to the maintainer if there's no pull request.

1. Read the failing code on main. Someone may have fixed it already. If afakt uses the fix, write that in the issue and stop. If nothing uses it yet, the failure can still happen. Say in the issue what still has to use the fix, and go on.
2. Search the open pull requests for a fix, and link it in the issue. If it fixes only a part, say what's left. If planned work replaces the code, say that too, and don't ask for a fix of the old code.
3. Decide whether it's a failure. Refusing a bad request isn't one, and neither is a missing feature. Explain that in the issue, correct its type, and stop.
4. Ask whether it could still happen if the code did what its authors meant. Otherwise it's only a defect. Write that in the issue and stop.
5. Look through the fault pages for the condition, such as a full disk. Don't search for what afakt got wrong.
6. If a page matches, add what this failure shows that the page doesn't say yet. Update its evidence, and its probability if this shows that it happens more often. If afakt or a person handled it in another way than the page says, correct the page. If an open pull request changes the same page, tell its author, and agree on who merges first.
7. If no page matches, write one.
8. Link the page from the issue if afakt should have handled it better. Otherwise, say in the issue that the handling is good enough.
9. If the page is new, ask which question in Analyze a change would have found it. Then ask that question about the steps before and after it. If none would have, propose a new question.

## Done when

- The issue links a fault page, or says that it's only a defect.
- The page's scores and handling fit what happened.
- If the fault is critical, it has a test, or an issue to write one.

## When to stop and ask

- **Someone lost work, and you may be able to save it.** Tell them before you change anything.
- **You can't tell whether afakt did the right thing.** Ask the maintainer.
- **It may be an attack.** Stop, and report it as a security problem, not in a public issue.
