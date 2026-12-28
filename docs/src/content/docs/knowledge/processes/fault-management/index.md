---
type: Process
title: Fault management
description: How people and agents keep track of the failure conditions that afakt can meet, and how afakt handles each one.
x-afakt-id: 01mag2b31qfb099t14mr1mbnj0
x-afakt-process-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T04:00:04Z"
sidebar:
  label: Overview
  order: 0
---

# Fault management

A fault is a known failure condition, such as a full disk or a database that's down. Most faults never go away. The job is to know about each one, and how to handle it. A defect is different: it's something wrong in afakt's own code.

## Goals

- The fault pages cover the failure conditions that afakt can meet, and show which ones do the most harm.
- Each page says what afakt does, what a person or an agent does, and which handling isn't built yet.
- Each critical fault has a test that causes it and checks the handling.
- An unexpected failure leads to a new page or a better one.

## When it runs

| Event | What to do |
| --- | --- |
| Someone builds or changes a feature | [Analyze a change](analyze-a-change.md) |
| Someone finds a bug, or afakt fails in use | [Triage a failure](triage-a-failure.md) |
| A change alters how afakt handles a fault | Update the system, the response, the scores, the Prevention, Detection, and Handling sections of the fault's page in the same pull request |
| An alarm goes off | Follow the procedure that its record names. afakt doesn't raise alarms yet. |

## Who does what

| Who | Does |
| --- | --- |
| The author of a change | Analyzes it, and updates the fault pages in the same pull request |
| The reviewer | Checks the system, the response, the scores, and what each test shows |
| Whoever looks into a bug | Links it to a fault page, or says that it's only a defect |
| The maintainer | Decides whether to accept a critical fault. Settles disagreements, such as whether something needs a fault page or only an issue |

## What comes out

- [Fault pages](/knowledge/engineering/faults/), one for each failure condition.
- Issues for defects, and for handling that someone should build.
- Tests that cause a fault and check what happens.

[How to write a fault page](fault-pages.md) explains the fields and the scores.

## How to tell that it works

- Released features don't have a critical fault without a test.
- Failures seldom come from a condition that has no fault page. Each one that does shows a gap in an analysis. A bug that's only a defect doesn't count.
