---
type: Security Control
title: "Control key for each workload (C7)"
sidebar:
  order: 7
description: "Each connection to a supervisor starts with a random key that only the user can read."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-24"
x-afakt-id: 01mafc4gskeztvhh8wrx5689gw
x-afakt-label: C7
x-afakt-tested: automated
x-afakt-relations:
  mitigates:
    - ../threats/control-from-another-account.md
x-afakt-code:
  - file: internal/adapter/control/control.go
    names: [Accept, Authenticate]
x-afakt-values:
  - text: 32 random bytes
    file: internal/adapter/control/control.go
    code: "KeySize = 32"
  - text: one second
    file: internal/adapter/control/control.go
    code: "conn.SetReadDeadline(time.Now().Add(time.Second))"
  - text: 64 connections
    file: internal/adapter/control/control.go
    code: "pendingLimit = 64"
x-afakt-requirements:
  - id: refuses-wrong-key
    text: The supervisor closes a connection that doesn't send the right key.
    evidence:
      - test: internal/adapter/control/control_test.go#TestControlAuthentication
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestKeylessKill
        shows: real-guest
  - id: accepts-right-key
    text: A command that has the key can use the workload.
    evidence:
      - test: internal/adapter/control/control_test.go#TestControlAuthentication
        shows: stand-in
      - test: internal/bootstrap/localworkload/localworkload_test.go#TestLocalControlKey
        shows: real-guest
  - id: limited-waiting
    text: The supervisor limits the number of connections that wait without a key, and the time that each one waits.
    evidence:
      - test: internal/adapter/control/control_test.go#TestControlPendingLimit
        shows: stand-in
  - id: private-folder
    text: Other accounts can't open the folder that has the key.
    evidence:
      - test: internal/adapter/outbound/vmprovider/local/boot_internal_test.go#TestStorage
        shows: stand-in
---

# Control key for each workload (C7)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R5](../threats/control-from-another-account.md) | Yes |

## How it works

Each workload has a key of 32 random bytes, in a folder that's private to the user. A connection to the control socket has one second to send that key, and the supervisor compares it in constant time. At most 64 connections can wait at once.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor closes a connection that doesn't send the right key. | `TestControlAuthentication`, `TestKeylessKill` |
| A command that has the key can use the workload. | `TestControlAuthentication`, `TestLocalControlKey` |
| The supervisor limits the number of connections that wait without a key, and the time that each one waits. | `TestControlPendingLimit` |
| Other accounts can't open the folder that has the key. | `TestStorage` |

## Limits

- Other processes of the user's account can read the key. They already have the user's rights.

## Source files

`Accept` and `Authenticate` in [`control.go`](../../../../../../../../internal/adapter/control/control.go). `TestControlAuthentication` and `TestControlPendingLimit` in [`control_test.go`](../../../../../../../../internal/adapter/control/control_test.go) check it, and `TestStorage` in [`boot_internal_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/local/boot_internal_test.go) checks the folder. With a real guest, `TestLocalControlKey` in [`localworkload_test.go`](../../../../../../../../internal/bootstrap/localworkload/localworkload_test.go) uses the right key, and `TestKeylessKill` in [`vz_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go) sends none and a wrong one.
