---
type: Security Control
title: "Minimal supervisor environment (C8)"
sidebar:
  order: 8
description: "The supervisor gets two environment variables and none of the user's tokens."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-31"
x-afakt-id: 01mafc4gsmen5bmc6mg091bftp
x-afakt-label: C8
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../guarantees/no-credentials.md
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/launch.go
    names: [supervisorEnv]
  - file: internal/driver/linux/cloudhypervisor/driver_linux.go
    names: [launch]
  - file: internal/driver/linux/cloudhypervisor/host_linux.go
    names: [check]
  - file: internal/driver/linux/vmsandbox/launcher.go
    names: [CheckHost, checkUserNamespace]
  - file: internal/modules/workloads/internal/adapters/vmprovider/launch.go
    names: [supervisorEnv]
  - file: internal/modules/workloads/internal/adapters/supervisor/proxy.go
    names: [startProxy]
  - file: internal/modules/workloads/internal/osdrivers/windows/proxysandbox/sandbox_windows.go
    names: [environment]
x-afakt-requirements:
  - id: no-token
    text: A registry token in the user's environment doesn't get to the supervisor.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stage_test.go#TestSupervisorEnvironment
        shows: stand-in
  - id: two-variables
    text: The supervisor gets the home folder and the temporary folder, and no other variable.
    evidence: []
  - id: no-programs
    text: On macOS the supervisor of `afakt` doesn't start other programs.
    evidence:
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestSandboxedSupervisor
        shows: real-guest
  - id: linux-programs
    text: On Linux the host probe inherits the supervisor's environment, and the hypervisor launcher starts with an empty environment.
    evidence: []
  - id: proxy-environment
    text: The supervisor behind `afakt-next` starts the workload proxy with an empty environment on macOS and Linux, and with only `LOCALAPPDATA`, `SystemRoot`, `TEMP`, and `TMP` on Windows.
    evidence: []
---

# Minimal supervisor environment (C8)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G2](../guarantees/no-credentials.md) | [R1](../threats/host-process-takeover.md) | In part |

## How it works

`afakt` fetches the images before starting the supervisor, which gets only `HOME` and `TMPDIR` from the user's environment. A registry token in the user's shell stays out of the supervisor, which doesn't download files.

On macOS the supervisor uses Apple's Virtualization framework and doesn't start other programs.

On Linux it starts two programs. Before each boot, `host.check` calls `vmsandbox.CheckHost`, which runs `bwrap … /bin/true` to check whether the host allows user namespaces. With `probe.Env` unset, the probe inherits `HOME` and `TMPDIR` from the supervisor. Then `launch` runs `afakt-workload launch-hypervisor` with an empty environment. The launcher becomes `/usr/bin/bwrap` to run the confinement mode that starts Cloud Hypervisor.

The supervisor behind `afakt-next` gets the same two variables. It also starts a program, the workload proxy, with an environment in place of its own, which is empty on macOS and Linux. Windows gives the proxy four variables instead: `LOCALAPPDATA`, `SystemRoot`, `TEMP`, and `TMP`. A stand-in for the proxy in its sandbox got these four in a trial on Windows 11.

## Requirements

| What must be true | Tests |
| --- | --- |
| A registry token in the user's environment doesn't get to the supervisor. | `TestSupervisorEnvironment` |
| The supervisor gets the home folder and the temporary folder, and no other variable. | None |
| On macOS the supervisor of `afakt` doesn't start other programs. | `TestSandboxedSupervisor` |
| On Linux the host probe inherits the supervisor's environment, and the hypervisor launcher starts with an empty environment. | None |
| The supervisor behind `afakt-next` starts the workload proxy with an empty environment on macOS and Linux, and with only `LOCALAPPDATA`, `SystemRoot`, `TEMP`, and `TMP` on Windows. | None |

## Limits

- The supervisor runs with the user's rights, so it can still read the user's files.

## Source files

`supervisorEnv` in [`launch.go`](../../../../../../../../internal/adapter/outbound/vmprovider/launch.go) sets the supervisor's environment. `TestSupervisorEnvironment` in [`stage_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stage_test.go) checks it.

`host.check` in [`host_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/host_linux.go) calls `CheckHost` in [`launcher.go`](../../../../../../../../internal/driver/linux/vmsandbox/launcher.go), where `checkUserNamespace` runs the probe. `launch` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) sets the launcher's empty environment.

For `afakt-next`, `supervisorEnv` in [`launch.go`](../../../../../../../../internal/modules/workloads/internal/adapters/vmprovider/launch.go) sets the supervisor's environment, and `startProxy` in [`proxy.go`](../../../../../../../../internal/modules/workloads/internal/adapters/supervisor/proxy.go) starts the proxy with an empty one. On Windows, `environment` in [`sandbox_windows.go`](../../../../../../../../internal/modules/workloads/internal/osdrivers/windows/proxysandbox/sandbox_windows.go) writes the four variables instead.
