---
type: Fault
title: The system can't shut the workload proxy in
description: The sandbox of the workload proxy can't be applied, such as on a Linux kernel before 7.0, so no workload starts.
x-afakt-id: 01mb5bh435fd49dfjs33f3xhkm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T06:15:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/osdrivers/linux/proxysandbox/tries_internal_test.go#TestASandboxThatCantBeApplied"
    shows: stand-in
x-afakt-code:
  - file: internal/modules/workloads/internal/osdrivers/linux/proxysandbox/sandbox.go
    names: [Apply, landlock, seccomp]
  - file: internal/modules/workloads/internal/osdrivers/macos/proxysandbox/sandbox.go
    names: [Apply]
  - file: internal/modules/workloads/afaktworkloadproxy/module.go
    names: [Run]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# The system can't shut the workload proxy in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 4 | 8, critical | Read in code | Stand in |

The workload proxy shuts itself in before it reads anything from the guest, with Landlock and seccomp on Linux, and with `sandbox_init` on macOS. If the system refuses the sandbox, the proxy ends.

## Effect

The workload doesn't start. Nobody loses work, because the container hasn't started. Severity is 2.

## Cause

- **The Linux kernel is older than 7.0.** The sandbox needs Landlock ABI 8, which can restrict every thread of a process at once. That's so on each such host, so probability is 4. A test refuses the Landlock call with a filter in place of an old kernel.
- **Something around afakt refuses seccomp or Landlock,** such as a container runtime.
- **macOS refuses the profile,** such as after an update that changes what a profile can say.
- **The Mac already has the worker in a sandbox.** A process takes one sandbox, so the proxy can't add its own. Seen in CI, where Bazel sandboxed a test.

## Prevention

None.

## Detection

The start fails. The supervisor's log has `shut the workload proxy in`, and then the reason, such as `the kernel's Landlock is too old for the sandbox` or `sandbox_init refused the workload proxy's sandbox`.

## Handling

### What afakt does

The proxy ends before it reads from the guest, and the start fails. No setting turns the sandbox off.

### What to do

Run the worker on Linux 7.0 or newer, where Landlock is on.

### Not built yet

A check of the host before a workload starts.
