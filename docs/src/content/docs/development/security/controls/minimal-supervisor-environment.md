---
type: Security Control
title: "Minimal supervisor environment (C8)"
sidebar:
  order: 8
description: "The supervisor gets two environment variables and none of the user's tokens."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsmen5bmc6mg091bftp
x-afakt-label: C8
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../threat-model/guarantees/no-credentials.md
  mitigates:
    - ../threat-model/threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/launch_darwin.go
    names: [supervisorEnv]
x-afakt-requirements:
  - id: no-token
    text: A registry token in the user's environment doesn't get to the supervisor.
    evidence:
      - test: internal/adapter/outbound/vmprovider/images_darwin_test.go#TestSupervisorEnvironment
        shows: stand-in
  - id: two-variables
    text: The supervisor gets the home folder and the temporary folder, and no other variable.
    evidence: []
  - id: no-programs
    text: The supervisor doesn't start other programs.
    evidence: []
---

# Minimal supervisor environment (C8)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G2](../threat-model/guarantees/no-credentials.md) | [R1](../threat-model/threats/host-process-takeover.md) | In part |

## How it works

The supervisor gets the home folder and the temporary folder from the user's environment, and no other variable. A registry token in the user's shell stays out of it.

The supervisor doesn't download anything or start other programs. `afakt` fetches the images before it starts the supervisor.

## Requirements

| What must be true | Tests |
| --- | --- |
| A registry token in the user's environment doesn't get to the supervisor. | `TestSupervisorEnvironment` |
| The supervisor gets the home folder and the temporary folder, and no other variable. | None |
| The supervisor doesn't start other programs. | None |

## Limits

- The supervisor runs with the user's rights, so it can still read the user's files.
- `TestSandboxedSupervisor` runs a supervisor that can't start other programs. CI doesn't run that test.

## Source files

`supervisorEnv` in [`launch_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/launch_darwin.go). `TestSupervisorEnvironment` in [`images_darwin_test.go`](../../../../../../../internal/adapter/outbound/vmprovider/images_darwin_test.go) checks it.
