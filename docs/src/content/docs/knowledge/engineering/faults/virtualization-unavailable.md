---
type: Fault
title: The computer can't run virtual machines
description: A Linux or Windows computer lacks something that each workload needs, or its user has no right to it.
x-afakt-id: 01mam1k3zzf76aypggkyqcn6tm
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: boot
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/linux/cloudhypervisor/driver_linux_test.go#TestMissingFromHost"
    shows: stand-in
  - test: "internal/driver/linux/vmsandbox/launcher_test.go#TestUnusableBubblewrap"
    shows: stand-in
  - test: "internal/driver/linux/vmsandbox/launcher_test.go#TestUserNamespaceRefused"
    shows: stand-in
  - test: "internal/driver/linux/vmsandbox/launcher_test.go#TestMinimumLandlockABI"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/windows/hcs/hcs_windows_test.go#TestNotMember"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/driver/linux/cloudhypervisor/host_linux.go
    names: [check]
  - file: internal/driver/linux/vmsandbox/launcher.go
    names: [CheckHost]
  - file: internal/modules/workloads/internal/osdrivers/windows/hcs/computecore_windows.go
    names: [checkHost, failure]
---

# The computer can't run virtual machines

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

Each workload is a virtual machine. On Linux, that needs KVM, the program Cloud Hypervisor from the release, `bubblewrap` with user namespaces, and Landlock from Linux 7.0 or later. On Windows, it needs Hyper-V, and an account in the group Hyper-V Administrators.

## Effect

No workload starts on that computer. Severity is 2, because a person has to change the computer first.

## Cause

Virtualization is off in the computer's firmware, a program is missing, user namespaces are off, the kernel is too old, or the user isn't in the right group. A cloud server often doesn't offer virtualization at all. Reproduced at `8b067635d` with stand-ins for the missing parts of Linux. On Windows, a test turns the refusal of the service into the error, and nobody has run a start on a computer that lacks either. Probability is 2, a guess.

## Prevention

None.

## Detection

The start fails. The error has `cloud-hypervisor is unavailable`, and then what's wrong:

| Problem | Error |
| --- | --- |
| Cloud Hypervisor is missing | `cloud-hypervisor is missing beside afakt-workload: install the release again` |
| Cloud Hypervisor can't run | `check cloud-hypervisor beside afakt-workload`, and `not an executable file` |
| `bubblewrap` is missing, or isn't a regular file | `install it with: sudo apt-get install --reinstall bubblewrap` |
| No user namespaces | `bubblewrap: create a user namespace`, and `allow unprivileged user namespaces` with the settings to change |
| The kernel is too old, or Landlock is off | `run Linux 7.0 or later, with landlock in the lsm= boot option` |
| No right to use KVM | `no access to /dev/kvm: add your user to the kvm group, then log in again (a user service also needs the user manager restarted)` |
| No KVM | `can't open /dev/kvm: turn on virtualization in the firmware, or nested virtualization for a VM, and load the kvm module` |

On Windows, the error has `hcs is unavailable`:

| Problem | Error |
| --- | --- |
| Hyper-V is off, or the edition lacks it | `turn Hyper-V on, in Windows Pro or Enterprise` |
| The account isn't in the group | `add this account to Hyper-V Administrators` |

The errors about `bubblewrap`, user namespaces, and Landlock also say `the sandbox can't run`. If `afakt-workload` itself is missing, [the error is another one](release-incomplete.md#detection).

On a Mac, afakt has no such check. There, it would look like [a workload that fails to start](guest-boot-fails.md).

A person can also see these from `afakt-worker-next`, before it runs any workload:

- **It refuses the folder of `link.sock` on Windows:** its log has `server link unreachable` and `the folder doesn't have the access list that afakt sets`, `/readyz` answers 503, and a new worker doesn't show in `worker list`.
- **It can't read the computer's memory:** its log has `worker report failed` and `read the total memory`. It doesn't send a report, so a new worker doesn't show in `worker list`, and a known one shows `unknown` after 30 seconds. This comes from reading the code.
- **`afakt-workload-next` isn't beside it:** `worker list` shows `false (TakesNoLaunchesYet)`. Its log doesn't say why, and `/readyz` still answers 200.
- **Another worker uses its data folder:** it exits with status 1 and `another afakt worker uses the folder`, and asks for its own `--data-dir`.

## Handling

### What afakt does

On Linux, it checks these requirements before each start. The first problem ends the start before the hypervisor gets its disks and sockets.

On Windows, `afakt-worker-next` checks at its start whether the computer has the functions of the Host Compute Service (HCS), and takes no launches without them. Membership of the group only shows later, when a start creates the virtual machine and fails with that error.

### What to do

Follow the error. Log out and in again after you add a user to a group. [Virtual machines on Windows](../architecture/workloads/windows-vmm.md#host-requirements) has the commands for Windows. If the computer can't offer virtualization, use a Mac or another Linux computer with an amd64 processor.

### Not built yet

The plan is that a worker checks the computer when it starts, and that `afakt doctor` prints the result. On Windows, a worker of `afakt-worker-next` [runs this check](../architecture/workloads/windows-vmm.md#in-the-first-iteration) at its start.
