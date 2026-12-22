---
type: Security Control
title: "Stop without the guest (C9)"
sidebar:
  order: 9
description: "The host stops a virtual machine without help from its guest."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsmfdstqq2bfpkm0q2w
x-afakt-label: C9
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../threat-model/guarantees/stop-without-cooperation.md
  mitigates:
    - ../threat-model/threats/delayed-stop.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise]
  - file: internal/adapter/outbound/vmprovider/stop_darwin.go
    names: [end, signal]
x-afakt-requirements:
  - id: ends-silent-supervisor
    text: The command ends a supervisor that doesn't answer a stop.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopFallback
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopRunsToItsEnd
        shows: stand-in
  - id: right-process
    text: The command doesn't signal a later process that has the same process ID.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopFallback
        shows: stand-in
  - id: delete-stops
    text: Deleting a running workload stops it.
    evidence:
      - test: internal/bootstrap/localworkload/local_darwin_test.go#TestLocalControlKey
        shows: real-guest
  - id: silent-guest
    text: A stop works when the guest doesn't answer.
    evidence: []
---

# Stop without the guest (C9)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G5](../threat-model/guarantees/stop-without-cooperation.md) | [R7](../threat-model/threats/delayed-stop.md) | In part |

## How it works

The supervisor stops the virtual machine without asking the guest. `afakt` gives the supervisor one second to answer, then ends it. The virtual machine ends with its supervisor.

Before `afakt` ends a supervisor, it compares the process ID and start time with its record. It doesn't signal a later process that has the same ID.

## Requirements

| What must be true | Tests |
| --- | --- |
| The command ends a supervisor that doesn't answer a stop. | `TestStopFallback`, `TestStopRunsToItsEnd` |
| The command doesn't signal a later process that has the same process ID. | `TestStopFallback` |
| Deleting a running workload stops it. | `TestLocalControlKey` |
| A stop works when the guest doesn't answer. | None |

## Limits

- If the supervisor refuses a stop, `afakt` doesn't end it. The command then reports an error, and the workload can keep running.
- `delete` waits up to 90 seconds for the guest to pass a health check before it stops the workload. It then reports an error, although the workload is gone.

## Source files

`supervise` in [`vz_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go), and `end` and `signal` in [`stop_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/stop_darwin.go). `TestStopFallback` and `TestStopRunsToItsEnd` in [`stop_darwin_test.go`](../../../../../../../internal/adapter/outbound/vmprovider/stop_darwin_test.go) check it. With a real guest, `TestLocalControlKey` in [`local_darwin_test.go`](../../../../../../../internal/bootstrap/localworkload/local_darwin_test.go) deletes a workload. That guest does answer.
