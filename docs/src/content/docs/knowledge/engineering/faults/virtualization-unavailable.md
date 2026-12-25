---
type: Fault
title: The computer can't run virtual machines
description: A Linux or Windows computer lacks something that each workload needs, or its user has no right to it.
x-afakt-id: 01mam1k3zzf76aypggkyqcn6tm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/cloudhypervisor/driver_linux_test.go#TestMissingFromHost"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/cloudhypervisor/host_linux.go
    names: [check]
  - file: internal/adapter/outbound/hcs/computecore.go
    names: [checkHost, failure]
---

# The computer can't run virtual machines

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

Each workload is a virtual machine. On Linux, that needs KVM and the program Cloud Hypervisor, and on Windows, it needs Hyper-V.

## Effect

No workload starts on that computer. Severity is 2, because a person has to change its settings first.

## Cause

Virtualization is off in the computer's firmware, a program is missing, or the user isn't in the right group. A cloud server often doesn't offer virtualization at all. Reproduced on Linux at `8b067635d` with stand-ins for the missing parts. The part about Windows comes from reading the code. Probability is 2, a guess. afakt runs workloads only on a Mac today. This needs commands or a worker that start them on Linux or Windows.

## Prevention

None.

## Detection

The start fails. The error says what's missing and what to do about it:

| System | Error |
| --- | --- |
| Linux | `cloud-hypervisor is unavailable: no access to /dev/kvm: add your user to the kvm group, then log in again (a user service also needs the user manager restarted)` |
| Linux | `cloud-hypervisor is unavailable: can't open /dev/kvm: turn on virtualization in the firmware, or nested virtualization for a VM, and load the kvm module` |
| Windows | `hcs is unavailable: add this account to Hyper-V Administrators` |
| Windows | `hcs is unavailable: turn Hyper-V on, in Windows Pro or Enterprise` |

On Linux, the same error also comes when Cloud Hypervisor is missing (`install the static build of Cloud Hypervisor (cloud-hypervisor-static) and point afakt at it`), when afakt's own program is missing (`install afakt-workload`), or when `the sandbox can't run`. Virtualization isn't the problem then.

On a Mac, afakt has no such check. There, it would look like [a workload that fails to start](guest-boot-fails.md).

## Handling

### What afakt does

On Linux, it checks these requirements before each start. The first problem ends the start before afakt makes any files. Windows reports a missing group only when afakt creates the virtual machine.

### What to do

Follow the error. Log out and in again after you add a user to a group. Think twice about Hyper-V Administrators, because a member can control every virtual machine on the computer.

### Not built yet

The plan is that a worker checks the computer when it starts, and that `afakt doctor` prints the result.
