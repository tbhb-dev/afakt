---
type: Security Control
title: "Stop without the guest (C9)"
sidebar:
  order: 9
description: "The host can stop a virtual machine without help from its guest."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-24"
x-afakt-id: 01mafc4gsmfdstqq2bfpkm0q2w
x-afakt-label: C9
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../guarantees/stop-without-cooperation.md
  mitigates:
    - ../threats/delayed-stop.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise]
  - file: internal/adapter/outbound/vz/driver.go
    names: [stop]
  - file: internal/adapter/outbound/vmprovider/stop_darwin.go
    names: [end, signal]
x-afakt-values:
  - text: one second
    file: internal/adapter/outbound/vmprovider/stop_darwin.go
    code: "answerLimit = time.Second"
x-afakt-requirements:
  - id: ends-silent-supervisor
    text: The command ends a supervisor that doesn't answer a stop.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopFallback
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/stop_darwin_test.go#TestStopRunsToItsEnd
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/refusal_darwin_test.go#TestStopSignalsNotListening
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
    text: Deleting a workload stops it even if its guest doesn't answer.
    evidence: []
---

# Stop without the guest (C9)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G5](../guarantees/stop-without-cooperation.md) | [R7](../threats/delayed-stop.md) | In part |

## How it works

The supervisor stops the virtual machine itself when the user runs `delete`, and doesn't ask the guest to shut down. After one second without an answer from the supervisor, `afakt` ends it. The virtual machine then ends too.

Before `afakt` ends a supervisor, it compares the process ID and start time with its record. It doesn't signal a later process that has the same ID.

## Requirements

| What must be true | Tests |
| --- | --- |
| The command ends a supervisor that doesn't answer a stop. | `TestStopFallback`, `TestStopRunsToItsEnd`, `TestStopSignalsNotListening` |
| The command doesn't signal a later process that has the same process ID. | `TestStopFallback` |
| Deleting a running workload stops it. | `TestLocalControlKey` |
| Deleting a workload stops it even if its guest doesn't answer. | None |

## Limits

- If the supervisor refuses a stop, `afakt` doesn't end it. The command then reports an error, and the workload can keep running.

## Source files

`supervise` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go), `stop` in [`driver.go`](../../../../../../../../internal/adapter/outbound/vz/driver.go), and `end` and `signal` in [`stop_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stop_darwin.go). `TestStopFallback` and `TestStopRunsToItsEnd` in [`stop_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stop_darwin_test.go) check it. `TestStopSignalsNotListening` does too, in [`refusal_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/refusal_darwin_test.go), where `TestStopNeverSignals` covers the first limit. With a real guest, `TestLocalControlKey` in [`local_darwin_test.go`](../../../../../../../../internal/bootstrap/localworkload/local_darwin_test.go) deletes a workload. That guest does answer.
