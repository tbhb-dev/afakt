---
type: Security Control
title: "One connection for each boot (C5)"
sidebar:
  order: 5
description: "A boot has one session with its guest. Once the guest has signed in, the port is closed."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-31"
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
  - file: internal/platform/spiffe/guestcheck/guestcheck.go
    names: [Read, Parse, ClientConfig]
  - file: internal/modules/workloads/internal/adapters/bootfiles/bootfiles.go
    names: [New, WriteInitrd, DiscardInitrd]
  - file: internal/modules/workloads/internal/adapters/workloadapi/client.go
    names: [Certificate]
  - file: internal/modules/workloads/internal/adapters/vmprovider/certificate.go
    names: [askCertificate]
  - file: internal/modules/workloads/internal/adapters/vmprovider/machine.go
    names: [addBootFiles]
  - file: internal/modules/workloads/internal/adapters/vmprovider/serve.go
    names: [discardBootInitrd]
  - file: internal/modules/workloads/internal/adapters/supervisor/port.go
    names: [openPort, accept, pass]
  - file: internal/modules/workloads/afaktworkloadproxy/signin.go
    names: [signIn]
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
  - id: only-own-host
    text: In the new programs, the guest refuses a host without the workload's ID from an authority of its boot files.
    evidence:
      - test: internal/platform/spiffe/guestcheck/guestcheck_test.go#TestOnlyTheHostOfTheWorkload
        shows: stand-in
  - id: only-own-certificate
    text: In the new programs, the supervisor takes only a certificate of its own workload, for its own key, from the server's authority, and no machine boots without one.
    evidence:
      - test: internal/modules/workloads/internal/adapters/workloadapi/certificate_server_test.go#TestNoCertificateOfAnotherWorkload
        shows: stand-in
      - test: internal/modules/workloads/internal/adapters/supervisor/host_certificate_internal_test.go#TestNoMachineBootsWithAWrongCertificate
        shows: stand-in
  - id: host-with-wrong-clock
    text: In the new programs, a wrong clock in the guest doesn't stop it from accepting its host.
    evidence:
      - test: internal/platform/spiffe/guestcheck/guestcheck_test.go#TestAWrongClock
        shows: stand-in
  - id: no-key-for-the-guest
    text: In the new programs, what the guest boots from has no private key of the connection.
    evidence:
      - test: internal/modules/workloads/internal/adapters/bootfiles/bootfiles_internal_test.go#TestNoPrivateKey
        shows: stand-in
      - test: internal/modules/workloads/internal/guest/agent/link_linux_test.go#TestTheHostDrivesTheGuest
        shows: stand-in
  - id: one-connection-without-proof
    text: In the new programs, the first connection whose handshake completes is the only one of the boot, also while that handshake runs.
    evidence:
      - test: internal/modules/workloads/afaktworkloadproxy/signin_internal_test.go#TestASecondConnectionGetsNothing
        shows: stand-in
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

For each boot, the supervisor listens on a port of the virtual machine. Both sides use Transport Layer Security (TLS) 1.3. As soon as the guest has signed in, the supervisor closes the port. After that, the session goes on, and it's the only one for this boot.

In `afakt-next`, the supervisor passes each connection unread to the workload proxy, which answers one handshake at a time. The first connection whose handshake completes is the only one of the boot, also if its session then fails. While a handshake runs, every other connection waits for its turn. A connection whose handshake fails, or takes too long, doesn't cost the boot, because the guest dials again.

Until the [new programs replace the present ones](../../../rfcs/0018-module-layout/index.md), the two differ in their proofs.

| | `afakt` | `afakt-next` |
| --- | --- | --- |
| The supervisor shows | A certificate that signs itself. The guest has a copy | A certificate with the workload's SPIFFE ID, which the server signed |
| The guest shows | A certificate of its own, with its key | Nothing |
| The guest boots from | Both certificates, and the guest's key | The certificates of the server's authority, and the ID. Neither is a secret |
| The guest accepts | That one certificate | A certificate from that authority with that ID and no other, whatever its clock says |

In `afakt-next`, the supervisor [gets that certificate from the server](../../../rfcs/0023-spiffe-identities/lifecycle.md#the-start-of-a-workload). Before the virtual machine starts, it makes a new key and sends a certificate request with its token. It takes a certificate only if the certificate has its own workload's ID and that key, and if an authority of its trust bundle signed it. A boot without such a certificate fails. Once the proxy has the key, the supervisor clears its copy. The guest checks the certificate without a clock, so afakt doesn't renew it.

A boot fails if no guest signs in within one minute. In `afakt`, it also fails if a guest shows another certificate.

**In the present programs,** the guest's key is in a file with mode `0600` on the computer, in the workload's private folder. The supervisor empties and deletes that file at the sign-in. If the boot fails, it does so at the end. What if something kills it before that? Then the next command for the workload does it.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses a guest without the certificate of this boot. | `TestAnotherBoot`, `TestRefusedCertificates` |
| After the sign-in, the port refuses connections, and no other one becomes a session. | `TestOneSession`, `TestStray` |
| In the new programs, the guest refuses a host without the workload's ID from an authority of its boot files. | `TestOnlyTheHostOfTheWorkload` |
| In the new programs, the supervisor takes only a certificate of its own workload, for its own key, from the server's authority, and no machine boots without one. | `TestNoCertificateOfAnotherWorkload`, `TestNoMachineBootsWithAWrongCertificate` |
| In the new programs, a wrong clock in the guest doesn't stop it from accepting its host. | `TestAWrongClock` |
| In the new programs, what the guest boots from has no private key of the connection. | `TestNoPrivateKey`, `TestTheHostDrivesTheGuest` |
| In the new programs, the first connection whose handshake completes is the only one of the boot, also while that handshake runs. | `TestASecondConnectionGetsNothing` |
| The supervisor closes the port when no guest signs in within one minute. | `TestFailedSignIn` |
| After the sign-in, the file with the guest's key doesn't exist. | `TestSignedInSupervisor`, `TestBootKey` |
| After a save, the guest's disks don't hold the key. | `TestBootKey` |
| Only the user can read the file with the guest's key. | `TestBootFiles` |
| After a crash, the next command for the workload empties and deletes the file. | `TestDiscard` |
| The supervisor keeps working when a guest tries to connect again. | `TestRepeatedDial`, `TestStray` |

## Limits

- A sign-in doesn't show what runs in the guest. Whoever takes over the guest's program has its session.
- In the new programs, the host takes whatever completes the handshake first. Who can that be? On Linux, the port is a Unix socket in the workload's private folder, and so a program of the same user could connect there before the guest does. No such program reaches the port on macOS or Windows, because it belongs to the virtual machine.
- In the new programs, the handshakes run one at a time. A connection that starts one and doesn't finish it delays the guest until the handshake times out.
- In the present programs, the key works only for its own boot. Once that boot's session exists, it's useless.
- Deleting isn't erasing: the data can stay in the computer's storage.

## Source files

`Start` in [`guest.go`](../../../../../../../../internal/adapter/supervisor/guest.go) waits for the sign-in, and `settle` closes the port. [`bootfiles.go`](../../../../../../../../internal/support/guestconn/bootfiles.go) writes and discards the file with the key. The supervisor calls it in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), and other commands do in [`lost.go`](../../../../../../../../internal/adapter/outbound/vmprovider/lost.go).

In the new programs, [`port.go`](../../../../../../../../internal/modules/workloads/internal/adapters/supervisor/port.go) passes the guest's connections on and closes the port, and `signIn` in [`signin.go`](../../../../../../../../internal/modules/workloads/afaktworkloadproxy/signin.go) takes the first one whose handshake completes. `Certificate` in [`client.go`](../../../../../../../../internal/modules/workloads/internal/adapters/workloadapi/client.go) gets the host's certificate from the server, `New` in [`bootfiles.go`](../../../../../../../../internal/modules/workloads/internal/adapters/bootfiles/bootfiles.go) makes the guest's two files, and the guest checks its host with [`guestcheck.go`](../../../../../../../../internal/platform/spiffe/guestcheck/guestcheck.go).
