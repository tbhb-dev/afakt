---
type: Fault
title: A workload's container service stops
description: The program that starts each command in the guest ends, and no command can run after that.
x-afakt-id: 01mafncxjne5jaz9xkb7c5mjk4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 4
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: high
x-afakt-tests: []
x-afakt-code:
  - file: internal/guest/pid1/init_linux.go
    names: [daemon, handle]
  - file: internal/guest/runtime/container.go
    names: [command]
---

# A workload's container service stops

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | High | 4 | 3 | 2 | Assumed | No |

In the guest, a program called containerd starts each command. The guest starts containerd once, at boot. If it ends, nothing starts it again.

## Effect

Every `exec` and `shell` fails until someone deletes the workload. `/workspace` is intact, but commands can't read it. Severity is 4 because the workload needs repair, and there's no way in to repair it.

## Cause

A crash, or the guest running out of memory and ending containerd to free some. Nobody has seen or triggered either one, so occurrence is a guess. From reading the code, afakt doesn't restart it.

## Prevention

None.

## Detection

Each command fails at once with an error from `ctr`, the tool that talks to containerd. The error arrives as if the command had printed it, with exit status 1. The health check still passes, because it doesn't ask containerd.

## Handling

### What afakt does

The command fails, and afakt doesn't do more than that.

### What to do

Copy the workload's folder if you need its files, then run `delete`.

### Not built yet

Nobody has decided whether the guest should restart containerd, or whether the health check should cover it.
