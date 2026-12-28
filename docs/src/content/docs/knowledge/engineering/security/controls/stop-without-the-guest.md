---
type: Security Control
title: "Stop without the guest (C9)"
sidebar:
  order: 9
description: "The host can stop a virtual machine without help from its guest."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsmfdstqq2bfpkm0q2w
x-afakt-label: C9
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../guarantees/stop-without-cooperation.md
  mitigates:
    - ../threats/delayed-stop.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [supervise]
  - file: internal/driver/macos/vz/driver.go
    names: [stop]
  - file: internal/adapter/outbound/vmprovider/stop.go
    names: [end, signal]
  - file: internal/driver/linux/cloudhypervisor/driver_linux.go
    names: [Destroy, launch]
x-afakt-values:
  - text: one second
    file: internal/adapter/outbound/vmprovider/stop.go
    code: "answerLimit = time.Second"
x-afakt-requirements:
  - id: ends-silent-supervisor
    text: The command ends a supervisor that doesn't answer a stop.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stop_test.go#TestStopFallback
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/stop_test.go#TestStopRunsToItsEnd
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/refusal_test.go#TestStopSignalsNotListening
        shows: stand-in
  - id: right-process
    text: The command doesn't signal a later process that has the same process ID.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stop_test.go#TestStopFallback
        shows: stand-in
  - id: delete-stops
    text: Deleting a running workload stops it.
    evidence:
      - test: internal/bootstrap/localworkload/localworkload_test.go#TestLocalControlKey
        shows: real-guest
  - id: silent-guest
    text: Deleting a workload stops it even if its guest doesn't answer.
    evidence: []
  - id: ends-with-supervisor
    text: On Linux, the virtual machine ends if something kills its supervisor.
    evidence:
      - test: internal/driver/linux/cloudhypervisor/driver_linux_test.go#TestVMEndsWithItsStarter
        shows: stand-in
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
| On Linux, the virtual machine ends if something kills its supervisor. | `TestVMEndsWithItsStarter` |

## Limits

- If the supervisor refuses a stop, `afakt` doesn't end it. The command then reports an error, and the workload can keep running.

## Source files

`supervise` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), `stop` in [`driver.go`](../../../../../../../../internal/driver/macos/vz/driver.go), and `end` and `signal` in [`stop.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stop.go). `TestStopFallback` and `TestStopRunsToItsEnd` in [`stop_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stop_test.go) check it. `TestStopSignalsNotListening` does too, in [`refusal_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/refusal_test.go), where `TestStopNeverSignals` covers the first limit. With a real guest, `TestLocalControlKey` in [`localworkload_test.go`](../../../../../../../../internal/bootstrap/localworkload/localworkload_test.go) deletes a workload. That guest does answer. On Linux, `Destroy` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) kills the hypervisor. `launch` in the same file has the kernel do that when the supervisor ends, and `TestVMEndsWithItsStarter` in [`driver_linux_test.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux_test.go) checks it.
