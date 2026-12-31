---
type: Fault
title: The guest can't check a repository out
description: A checkout before the main command that fails or gets cut off.
x-afakt-id: 01mb1a6x3cee3a57pbmfmynpd2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:26:48Z"
x-afakt-fault-step: checkout
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/guest/runtime/checkout_internal_test.go#TestCheckoutFails"
    shows: stand-in
  - test: "internal/guest/runtime/checkout_internal_test.go#TestCheckoutNeedsEmptyWorkspace"
    shows: stand-in
  - test: "internal/guest/runtime/checkout_state_internal_test.go#TestCheckoutCut"
    shows: stand-in
  - test: "internal/guest/runtime/checkout_state_internal_test.go#TestCheckoutOutputNotRead"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/checkout_linux_test.go#TestCheckoutStreams"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/guest/runtime/checkout_linux.go
    names: [WorkspaceCheckout, checkOut, verdict, removeBundle]
  - file: internal/guest/runtime/checkout_task_linux.go
    names: [step, drain]
---

# The guest can't check a repository out

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

With `workspace.checkout`, the guest checks a commit of a bundle out before the main command starts. No host sends the call yet.

## Effect

The workload never starts its command, and nobody can try again in the same workspace. Severity is 2, because a new workload, after a change to the image or the request, gets past it. The command hasn't run, so the workload has no work to lose.

## Cause

- The image has no `/bin/sh` or no `git`.
- The bundle has damage, or another commit than the request.
- The input has fewer or more bytes than the host announced, or its stream breaks off.
- The workspace has files already.
- The disk fills up.
- A time limit, a cancel from the host, or a shutdown cuts it off.

At commit `4ff5d7eef`, tests reproduced all but the full disk, with real Git and a stand-in for containerd. A trial in a real virtual machine also reproduced a damaged bundle, another commit, a missing byte and an extra one, a cancel, the time limit, and a shutdown. The full disk comes from reading the code. The probability is a guess.

## Prevention

None.

## Detection

None, because no host sends the call yet. Its error has one of the reasons in the [VM control API](../architecture/workloads/vm-control-api.md#checkout-of-a-commit), with the end of what Git printed.

## Handling

### What afakt does

The guest ends the checkout's processes and removes its containers, along with the bundle. Every later `container.start` gets an error.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the host destroy the virtual machine and begin again with empty disks, once it sends the call.
