---
description: What afakt is for, the quality goals it keeps and who it serves.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T06:17:29Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Introduction and goals
type: Architecture Overview
sidebar: {order: 1}
---

# 1. Introduction and goals

## Requirements overview

afakt is a factory for agent work. It coordinates work and runs AI agents in sandboxes. It also keeps the record of both. A person, an agent or an automation creates an [agent task or an agent conversation](agents/tasks-and-conversations.md), with a harness such as Claude Code, Codex, or Antigravity. Behind each is one agent, which has launches one after another. afakt places each launch on a worker and runs it in a Linux microVM of its own, then tracks it to the end and keeps what it produced and what it did.

The execution layer doesn't model issues, pull requests, or reviews. Workflows for those call the same API. Agents and their launches follow these rules:

- **Launches run in a microVM.** A harness never runs as a plain process on a host. The microVM is the security boundary.
- **Launches go through Temporal.** The API records an agent with its first launch, and workflows drive each launch. The API server never starts a guest or a harness itself.
- **No ambient credentials.** afakt never puts a model credential, or the value of an entry of [`credentials`](../../rfcs/0009-credential-brokering/index.md), into a guest. The LLM gateway adds model credentials in the server, and the workload's proxy adds those of its entries. A site can still repeat a value in an answer, or give the guest a short-lived credential of its own.
- **No workflow steps inside the maker.** The maker edits its workspace, commits, and writes [results](workloads/input-output.md). The workflow performs its push, pull request, and review outside the maker's workload. A workload may still use its entries, which can include writes through GitHub's API.

A launch runs `headless`, with one prompt and a parsed result, or over the Agent Client Protocol (ACP), where it's open and steerable as a session. Either way, the conversation is an agent session, and afakt keeps its transcript after the launch ends.

## Quality goals

| Priority | Goal | What it means here |
| --- | --- | --- |
| 1 | Isolate | A hostile guest can't affect anything outside its workload. Model credentials and signing keys stay in the server, and afakt doesn't log a credential. A brokered value goes to the workload's trusted proxy, with the [documented risks](../../rfcs/0009-credential-brokering/security.md#limits-of-the-protection) of a compromised proxy or a repeated value. A revoked worker can't act. |
| 2 | Own once | One owner controls each workload, launch, and session. A stale owner's writes fail after a takeover or a restart, or at an upgrade handover. |
| 3 | Record | afakt doesn't lose records or fences, or any transcript, and each action has a record. afakt records each model request and tool call before sending it upstream. |
| 4 | End | An ended launch stops running and loses model access, and its claims end with it. |
| 5 | Keep serving and tell | afakt keeps admitting and recording work through restarts and upgrades. When a function fails, a responder learns of it, first an agent where one can act, then the operator. |

[Section 10](10-quality-requirements.md) turns these goals into scenarios.

## Stakeholders

| Role | Expectation |
| --- | --- |
| Operator | Runs afakt on their own machines and signs in model accounts. Starts and steers agent work, answers alarms, and can see and stop everything. |
| Caller | A person, agent or automation that creates agent tasks and conversations through the API or command-line tool and reads the results. |
| Agent responder | An agent that handles an alarm within the authority its definition grants. |
| Contributor | Changes afakt and needs to know which component handles each responsibility. |
| Reviewer | Judges changes and agents' results against this architecture. |
