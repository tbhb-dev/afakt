---
type: Process
title: Knowledge management
description: How people and agents keep these docs true, free of repetition, and small enough to use.
x-afakt-id: 01maxf5ee6fwarpf34s458f72n
x-afakt-process-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:39:59Z"
sidebar:
  label: Overview
  order: 0
---

# Knowledge management

People and agents build afakt from these docs. A program puts the pages about a piece of code into the instructions for each change to it, so a wrong sentence here leads to wrong work.

## Goals

- What a page says about afakt is true today, or the page marks it as planned.
- Each fact has one home, and other pages link to it.
- Each word that afakt uses in a way of its own has one definition in [Terms](/knowledge/terms/).
- Someone who changes code finds the pages about it.
- A page that nobody needs goes away.

## When it runs

| Event | What to do |
| --- | --- |
| A change alters something that a page describes | Correct the page in the same pull request |
| A word needs a definition, a new name, a replacement, or retirement | [Manage terms](manage-terms.md) |
| A change needs a new screen of the web UI, or changes the layout or the states of one | [Propose a screen with a mockup](web-ui-mockups.md) |
| A new page describes code | Name the code in `x-afakt-paths`, or in `x-afakt-code` for a fault or a security control, as the [relations guide](../../engineering/guides/relations.md) explains |
| A change adds a requirement, or changes how afakt meets one | Name the requirement under `describes` on the architecture page that explains how afakt meets it, in the same pull request. Remove the link where the page doesn't explain it anymore. Constraints and security controls work the same way. |
| Every day | Audit the pages whose code changed most since the last check, and look through one area for repeated or needless pages |
| Someone finds a wrong sentence | Correct it, or open an issue when the right answer isn't clear |
| Something else replaces a page | Retire the page if other pages or people still refer to it. Otherwise delete it, and correct the links. A [requirement always stays](../requirements-management/manage-requirements.md#retire-a-requirement), with the status `retired`. |

## Who does what

| Who | Does |
| --- | --- |
| The author of a change | Runs `af kb assemble --file PATH` to find the pages about the code, and corrects them |
| The reviewer | Checks the change against these pages, and reports each contradiction |
| The auditor | Compares pages with the code, and only reports |
| Whoever looks after an area | Corrects, merges, or retires what the audit found there |
| The maintainer | Confirms the draft rules, and decides when two pages conflict and the code doesn't settle it |

## What comes out

- Pull requests that correct, merge, or retire pages.
- A verdict for each audited page, with the commit that the auditor read. The page comes up again when its code changes.

## Automatic checks

`af kb check` runs on every pull request. It finds broken links and relations, missing files, and incomplete front matter. It can't tell whether a sentence is true, so the audit does that.

## How to tell that it works

- The audit finds fewer wrong statements from week to week.
- The list of pages whose code changed since their last check gets shorter.
- Reviewers seldom find that a page contradicts correct code.
