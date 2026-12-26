---
type: Security Control
title: "Minimal supervisor environment (C8)"
sidebar:
  order: 8
description: "The supervisor gets two environment variables and none of the user's tokens."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-23"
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
    text: On macOS the supervisor doesn't start other programs. On Linux it starts only the hypervisor launcher, with an empty environment.
    evidence: []
---

# Minimal supervisor environment (C8)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G2](../guarantees/no-credentials.md) | [R1](../threats/host-process-takeover.md) | In part |

## How it works

`afakt` fetches the images before starting the supervisor, which gets only `HOME` and `TMPDIR` from the user's environment. A registry token in the user's shell stays out of the supervisor, which doesn't download files.

On macOS the supervisor uses Apple's Virtualization framework and doesn't start other programs. On Linux the supervisor runs `afakt-workload launch-hypervisor` with an empty environment, and the launcher becomes `/usr/bin/bwrap` to run the confinement mode that starts Cloud Hypervisor.

## Requirements

| What must be true | Tests |
| --- | --- |
| A registry token in the user's environment doesn't get to the supervisor. | `TestSupervisorEnvironment` |
| The supervisor gets the home folder and the temporary folder, and no other variable. | None |
| On macOS the supervisor doesn't start other programs. On Linux it starts only the hypervisor launcher, with an empty environment. | None |

## Limits

- The supervisor runs with the user's rights, so it can still read the user's files.
- `TestSandboxedSupervisor` runs a supervisor that can't start other programs. CI doesn't run that test.

## Source files

`supervisorEnv` in [`launch.go`](../../../../../../../../internal/adapter/outbound/vmprovider/launch.go) sets the supervisor's environment. `TestSupervisorEnvironment` in [`stage_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stage_test.go) checks it. `launch` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) sets the launcher's empty environment.
