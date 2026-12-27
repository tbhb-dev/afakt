---
type: RFC
title: Errors
description: How afakt treats an error from where it enters to the person or the report, so that known faults keep their names and nothing gets lost.
x-afakt-id: 01mawp74vqe0v90g3d0jnapdra
x-afakt-label: RFC-0002
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-27T21:24:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-27T21:24:00Z"
tags: [errors, faults, fault-management]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Errors

This proposes one way to treat errors that fits [fault management](../../processes/fault-management/index.md). It's a draft, and the operator still has to decide on it. The traces, the exact rules, and the numbers are in [Evidence and rules](evidence.md).

## Problem

**Today, errors in afakt carry a lot of text, but often lose what matters on the way.** Some examples from the code:

- If afakt can't read its database, the code knows it. A request to a model gets that answer. Reading an LLM profile can still end in a 500 with `the server's log says what failed`, and the log then only says `the cause may hold private data`.
- With `--local`, afakt reports a stalled download by its name. Then the failed command deletes the log with the report.
- If the start of a workload fails with a known fault, and afakt can't delete its files either, the person sees only the first. They don't see the hint on how to clean up.

## Proposal

**Each kind of code that meets an error has one job:**

1. **The adapter, where it enters, says what happened.** If there's a fault page and the adapter can be sure, it uses the fault's name. It adds only what the error doesn't say, such as the host. If the error's own text could hold a secret or a stranger's words, the adapter replaces it.
2. **What it means depends on the use case.** `secret not found` is a wrong ID in one place, and good news after a delete in another. If the use case can't do anything about an error, it passes it on unchanged.
3. **The code that stops passing it on, ends it.** Often, that's a command or an API handler. It can also be a loop in the background, or code that turns the error into a result such as `lost`.

**A failure ends in one of three ways:**

| | What has to change | The person sees | Who reports it |
| --- | --- | --- | --- |
| **Refusal** | The request | What's wrong with it, and how to fix it | Nobody |
| **Known fault** | Something else, and it has a fault page | The fault's name, and what to do | The code that finds it |
| **Unknown failure** | Nobody knows yet | That it failed, and where to look | For now, a line in the log |

**A known fault has one source of reports.** It reports when it finds the fault, and each change after that, such as when afakt gives up or the fault ends. Other code that meets the same error doesn't report it again.

An agent sorts the unknown failures later. Some are defects, and the others belong to a fault page. If there's no page yet, the agent writes one, and the catalog grows from what happens in use.

**A refusal can come from a known fault.** With a locked keychain, the server refuses an agent launch with the code `profile-not-ready`, as today. In the future, the text also says that it's the keychain, and what to do. The code that tried the keychain reports the fault.

**Special cases:**

- **Not every error is a failure.** A cancellation isn't one, and neither is the exit status of someone's own program.
- **A failed cleanup** is a second failure. The person sees both, with the first one's code.
- **The checks of a `--local` command, before its workload has a record,** only show a fault. Nobody collects reports there, and on a full disk there's no place for one.
- **A name changes nothing else.** It doesn't decide whether afakt tries again, or which exit status a command has.

## What changes

- **These rules change, without a new one:**
  - **Wrapping ([`go-002`](../../../../../rules/engineering/go.yaml#go-002)):** today, every error needs a wrapper. In the future, only an error from outside afakt needs one, and only if it doesn't say enough by itself.
  - **The error line of a command ([`errors-and-exit-codes-006`](../../../../../rules/engineering/errors-and-exit-codes.yaml#errors-and-exit-codes-006)):** the line also says what else failed, such as the cleanup.
- **The standard for fault handling gets an exception** for the checks of `--local` commands above.
- **Machines refuse empty wrappers** (394 today), and ask for context only where it's missing. For that, the linter `wrapcheck` stays on with a narrower setting. It skips afakt's own errors, and calls that already name the file or address. That leaves about 50 places instead of about 500. It also differs from tbhb-dev/afakt#1810, which wants a finding for a bare `os.Open` error, and no exceptions in the code. Here, that error passes, because it already contains the path, and some exceptions stay, each with a reason.
- **The shared code comes first,** in four small steps. Then trying again no longer depends on the name, and a command can show a second failure without a secret in it or a wrong exit status. A failed `--local` start keeps its log. The command prints the log's path, and afakt keeps the last five.
- **Then the code follows,** one area at a time, together with the refactoring that's running anyway.

Codes in the API keep their names, and the log stays as careful with private data as today. If afakt can't read its database, the API says so.

## Open question

**May these two rules change, with the one exception, and may the linter skip errors such as those of `os.Open`?** The recommendation is yes.
