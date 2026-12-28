---
type: Security Control
title: "One connection for each boot (C5)"
sidebar:
  order: 5
description: "The guest signs in with the certificate of its boot. After that, the supervisor closes the port."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gskedaas5qdt2dx8yty
x-afakt-label: C5
x-afakt-tested: automated
x-afakt-relations:
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
    names: [Start, settle, signInLimit]
  - file: internal/support/guestconn/bootfiles.go
    names: [WriteInitrd, DiscardInitrd]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [sign, discardSigned]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [discardBoot]
x-afakt-values:
  - text: one minute
    file: internal/adapter/supervisor/guest.go
    code: "signInLimit = time.Minute"
x-afakt-requirements:
  - id: only-this-boot
    text: The supervisor refuses a guest without the certificate of this boot.
    evidence:
      - test: internal/support/guestconn/handshake_internal_test.go#TestAnotherBoot
        shows: stand-in
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestRefusedCertificates
        shows: stand-in
  - id: one-session
    text: After the sign-in, the port refuses connections, and no other one becomes a session.
    evidence:
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestOneSession
        shows: stand-in
      - test: internal/adapter/outbound/vz/boottest/boot_test.go#TestStray
        shows: real-guest
  - id: closes-without-guest
    text: The supervisor closes the port when no guest signs in within one minute.
    evidence:
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestFailedSignIn
        shows: stand-in
  - id: key-goes
    text: After the sign-in, the file with the guest's key doesn't exist.
    evidence:
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestSignedInSupervisor
        shows: real-guest
      - test: internal/adapter/outbound/vz/boottest/boot_test.go#TestBootKey
        shows: real-guest
  - id: key-off-disks
    text: After a save, the guest's disks don't hold the key.
    evidence:
      - test: internal/adapter/outbound/vz/boottest/boot_test.go#TestBootKey
        shows: real-guest
  - id: key-private
    text: Only the user can read the file with the guest's key.
    evidence:
      - test: internal/support/guestconn/bootfiles_internal_test.go#TestBootFiles
        shows: stand-in
  - id: key-after-crash
    text: After a crash, the next command for the workload empties and deletes the file.
    evidence:
      - test: internal/adapter/outbound/vmprovider/lost_test.go#TestDiscard
        shows: stand-in
  - id: works-after-repeated-dials
    text: The supervisor keeps working when a guest tries to connect again.
    evidence:
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestRepeatedDial
        shows: real-guest
      - test: internal/adapter/outbound/vz/boottest/boot_test.go#TestStray
        shows: real-guest
---

# One connection for each boot (C5)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R1](../threats/host-process-takeover.md) | Yes |

## How it works

For each boot, the supervisor makes a certificate for itself and another one for the guest. In the first file system that it boots from, the guest finds its certificate with the key, and the supervisor's certificate. Both sides use Transport Layer Security (TLS) 1.3. They don't accept another certificate.

As soon as the guest has signed in, the supervisor closes the port of the virtual machine. The session goes on, and there's no second one. The boot fails if no guest signs in within one minute, or if one shows another certificate.

On the computer, the guest's key is in a file with mode `0600`, in the workload's private folder. The supervisor empties and deletes that file at the sign-in. If the boot fails, it does so at the end. What if something kills it before that? Then the next command for the workload does it.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses a guest without the certificate of this boot. | `TestAnotherBoot`, `TestRefusedCertificates` |
| After the sign-in, the port refuses connections, and no other one becomes a session. | `TestOneSession`, `TestStray` |
| The supervisor closes the port when no guest signs in within one minute. | `TestFailedSignIn` |
| After the sign-in, the file with the guest's key doesn't exist. | `TestSignedInSupervisor`, `TestBootKey` |
| After a save, the guest's disks don't hold the key. | `TestBootKey` |
| Only the user can read the file with the guest's key. | `TestBootFiles` |
| After a crash, the next command for the workload empties and deletes the file. | `TestDiscard` |
| The supervisor keeps working when a guest tries to connect again. | `TestRepeatedDial`, `TestStray` |

## Limits

- The certificate shows which boot the guest belongs to. It doesn't show what runs in the guest. Whoever takes over the guest's program has its session.
- The key works only for its own boot. Nobody can use it once that boot's session exists.
- Emptying and deleting the file doesn't erase the data from the computer's storage.

## Source files

`Start` in [`guest.go`](../../../../../../../../internal/adapter/supervisor/guest.go) waits for the sign-in, and `settle` closes the port. [`bootfiles.go`](../../../../../../../../internal/support/guestconn/bootfiles.go) writes and discards the file with the key. The supervisor calls it in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), and other commands do in [`lost.go`](../../../../../../../../internal/adapter/outbound/vmprovider/lost.go).
