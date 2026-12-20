---
description: Quality scenarios for afakt and how each one is checked.
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:18b0c27e4852f616
    at: "2026-12-18T00:53:45Z"
status: draft
updated: "2026-12-18"
tags: [afakt, architecture]
title: Quality requirements
type: Architecture Overview
---

# 10. Quality requirements

## Quality tree

The goals from [section 1](01-introduction-and-goals.md): isolation, durability, operability and evolvability.

## Scenarios

| Goal | Scenario | Check |
| --- | --- | --- |
| Isolation | A guest asks the host to relay to a non-loopback address. The guest init refuses with `errRelay`. | `configure` in `internal/guest/pid1/init_linux.go`. |
| Isolation | A process in a workload opens a port. Nothing reaches it until `Session.Authorize` allows that port. | `TestExec` in `internal/bootstrap/worker/workload_test.go` |
| Durability | An operator kills a running launch. The launch ends `Cancelled` with reason `Killed`, and cleanup leaves its guest idle for the next launch. | `TestAgents` in `internal/bootstrap/server/agents_internal_test.go` |
| Durability | A new build replays recorded histories of the launch workflows without nondeterminism errors. | `TestAgentReplay` in the same file |
| Operability | A started `afakt` binary answers `/healthz`. | `cmd/afakt/main_test.go` |
| Evolvability | A change makes a domain package import an adapter. The build fails. | `arch_violation_test.sh` and the go-arch-lint check |
| Evolvability | A new store or VM provider behaves like the existing ones. | The `storetest` and `vmprovidertest` contract suites |
