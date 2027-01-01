---
type: Security Control
title: "Public addresses only (C14)"
sidebar:
  order: 14
description: "The supervisor checks each address before it connects a guest, and refuses the computer and private networks, except for a private address that the user allowed."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01maq9kra7eavtcp8r6gg0cpb1
x-afakt-label: C14
x-afakt-tested: automated
x-afakt-relations:
  satisfies:
    - ../guarantees/no-private-networks.md
  mitigates:
    - ../threats/attacks-on-other-computers.md
x-afakt-code:
  - file: internal/adapter/outbound/egress/dialer.go
    names: [Dial, resolve, control]
  - file: internal/adapter/outbound/egress/policy.go
    names: [Check, interfaceNetworks]
  - file: internal/bootstrap/workload/workload.go
    names: [connectPublic]
  - file: internal/domain/network/address.go
    names: [CheckAddress, denied]
  - file: internal/domain/workload/local.go
    names: [ParsePrivateTarget]
x-afakt-requirements:
  - id: every-workload
    text: Each local workload gets these checks, also one that has an LLM profile.
    evidence:
      - test: internal/bootstrap/workload/workload_internal_test.go#TestLocalEgress
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/images_test.go#TestBootConnect
        shows: stand-in
  - id: special-ranges
    text: The supervisor refuses private, loopback, link-local, shared, and special-purpose addresses.
    evidence:
      - test: internal/domain/network/address_test.go#TestRanges
        shows: stand-in
      - test: internal/adapter/outbound/egress/dialer_internal_test.go#TestDialRefused
        shows: stand-in
  - id: hidden-addresses
    text: An IPv4 address that's mapped into IPv6 or has the standard NAT64 prefix gets the same answer as on its own.
    evidence:
      - test: internal/domain/network/address_test.go#TestInnerAddresses
        shows: stand-in
  - id: own-networks
    text: The supervisor refuses each network that the computer has an interface in, also after a change. If it can't list them, it refuses every address.
    evidence:
      - test: internal/domain/network/address_test.go#TestOwnNetworks
        shows: stand-in
      - test: internal/adapter/outbound/egress/policy_internal_test.go#TestNilOwnListsInterfaces
        shows: stand-in
      - test: internal/adapter/outbound/egress/policy_test.go#TestOwnNetworksChange
        shows: stand-in
      - test: internal/adapter/outbound/egress/policy_test.go#TestOwnNetworksFail
        shows: stand-in
  - id: only-the-exception
    text: An exception opens one private IPv4 address and port, and never an address of the computer.
    evidence:
      - test: internal/adapter/outbound/egress/policy_test.go#TestAllowedOpensNothingElse
        shows: stand-in
      - test: internal/domain/workload/private_test.go#TestParsePrivateTarget
        shows: stand-in
  - id: one-workload
    text: An exception for one workload doesn't open anything for another one.
    evidence:
      - test: internal/bootstrap/workload/workload_internal_test.go#TestTwoWorkloadsAllowed
        shows: stand-in
  - id: whole-answer
    text: One refused address in the answer for a name refuses the name.
    evidence:
      - test: internal/adapter/outbound/egress/dialer_internal_test.go#TestDialRefused
        shows: stand-in
  - id: checked-again
    text: The check runs again on the address that the socket connects to.
    evidence:
      - test: internal/adapter/outbound/egress/dialer_internal_test.go#TestControl
        shows: stand-in
  - id: internal-names
    text: The supervisor refuses each name of afakt itself but the model's.
    evidence:
      - test: internal/adapter/outbound/egress/dialer_internal_test.go#TestDialInternal
        shows: stand-in
---

# Public addresses only (C14)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R10](../threats/attacks-on-other-computers.md) | Yes |

## How it works

When a guest requests a connection, the supervisor looks up the name itself. It then checks each address in the answer and refuses these:

- private, loopback, link-local, and shared addresses
- the metadata services of cloud providers
- the ranges that the Internet Assigned Numbers Authority (IANA) keeps for special purposes
- each network that the computer has an interface in, even with public addresses

One refused address in the answer refuses the whole name. As a socket connects, the same check runs once more on the address that it uses.

The user can make one kind of exception. With `--allow-private ADDRESS:PORT`, a new workload can also connect to that private IPv4 address and port. That doesn't work for the computer's own addresses. No setting turns off anything else, and a guest can't add an exception.

These checks also apply to a guest that somebody took over, because the supervisor doesn't rely on the resolver inside the guest.

In the new tree of [RFC-0018](../../../rfcs/0018-module-layout/index.md), which isn't the one in use yet, the workload proxy does the same at each [name lookup](../../architecture/workloads/network-egress.md#name-lookups). It asks the computer's name servers itself, and one refused address in the answer makes the name not exist. The guest gets a virtual address, and the proxy connects only to addresses that it checked. It doesn't ask a name server for a name under `afakt.internal`, `localhost`, or `local`. `TestOneRefusedAddressRefusesTheName`, `TestKeptAnswersEnd`, and `TestLocalNamesStay` cover that. A name leaves the computer at the lookup there, also if no program connects.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each local workload gets these checks, also one that has an LLM profile. | `TestLocalEgress`, `TestBootConnect` |
| The supervisor refuses private, loopback, link-local, shared, and special-purpose addresses. | `TestRanges`, `TestDialRefused` |
| An IPv4 address that's mapped into IPv6 or has the standard NAT64 prefix gets the same answer as on its own. | `TestInnerAddresses` |
| The supervisor refuses each network that the computer has an interface in, also after a change. If it can't list them, it refuses every address. | `TestOwnNetworks`, `TestNilOwnListsInterfaces`, `TestOwnNetworksChange`, `TestOwnNetworksFail` |
| An exception opens one private IPv4 address and port, and never an address of the computer. | `TestAllowedOpensNothingElse`, `TestParsePrivateTarget` |
| An exception for one workload doesn't open anything for another one. | `TestTwoWorkloadsAllowed` |
| One refused address in the answer for a name refuses the name. | `TestDialRefused` |
| The check runs again on the address that the socket connects to. | `TestControl` |
| The supervisor refuses each name of afakt itself but the model's. | `TestDialInternal` |

## Limits

- The supervisor looks up a name before it can check the address. A guest can make the computer send a query for any name to its DNS server, which is often the router. For a name that ends in `.local`, macOS asks the whole local network.
- The router's own public address isn't refused. Neither are public IPv6 addresses in a part of the user's site where the computer has no interface.
- NAT64 lets IPv6 networks connect to IPv4 addresses. If the user's network has a NAT64 prefix of its own, a guest can use it to name a private IPv4 address, and the supervisor doesn't recognize that.
- A connection takes the computer's routes. If the computer uses a virtual private network, a guest can connect through it to servers that only accept that network's users.
- Every port of a public address is open to the guest.
- Behind an exception, every program in the workload can use that service. If the service passes connections on, such as a proxy, the guest gets to whatever it can connect to.

## Source files

`CheckAddress` in [`address.go`](../../../../../../../../internal/domain/network/address.go) has the rules, and `denied` lists the ranges. `Check` in [`policy.go`](../../../../../../../../internal/adapter/outbound/egress/policy.go) gives it the networks of the computer. `Dial` in [`dialer.go`](../../../../../../../../internal/adapter/outbound/egress/dialer.go) looks up a name and applies them, and `control` applies them to the socket. `connectPublic` in the supervisor's [`workload.go`](../../../../../../../../internal/bootstrap/workload/workload.go) gives each local workload this dialer. `ParsePrivateTarget` in [`local.go`](../../../../../../../../internal/domain/workload/local.go) reads an exception.
