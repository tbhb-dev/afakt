---
type: Threat Model
title: "Business context"
sidebar:
  order: 1
description: What local workloads are for, who uses them, the data they handle, and the risks accepted.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-28"
---

# Phase 1: Business context

This phase follows MAESTRO's business context analysis (playbook 06, phase 1).

## Summary

| Field | Value |
| --- | --- |
| Application | `afakt workload --local` |
| Business domain | Software development: a disposable Linux machine for commands that the user doesn't want to run on their computer itself. With an LLM profile, programs in it can use a model |
| Data classification | Internal by default. A guest contains what the user types into it and what its commands write. With `--repo`, Confidential, because the guest also has the files of a commit. With an LLM profile, Restricted, because the server has the user's credential for the model provider |
| Regulatory requirements | None |
| Criticality | Low |
| User base | One person, at a terminal on their own computer |
| Agent type | None. The user can start an agent by hand, and afakt treats it like any other program |
| Autonomy level | None |

## Impact of an attack

- **The user's computer.** This is the worst case. The `afakt` command and the supervisor run with all the rights of the user's account. Code that takes one of them over can read the user's files and act with their credentials.
- **The account at the model provider.** With an LLM profile, a program in the workload can use it up.
- **Other computers.** A program in the workload can attack them on the internet. The traffic comes from the user's own address.
- **The workload.** An attacker inside the guest controls everything in it, and can send it out. The user can delete it and create another.

## Security requirements

- **The virtual machine is the security boundary.** A finding matters if it's a way out of the guest. The way out can lead to the computer or another workload, or into a private network. afakt allows connections to public addresses, and to private ones that the user opens.
- **A stop works without the guest's help.**
- **afakt doesn't add a credential of the user to a guest.** The user can still put one there, for example in a commit that `create --repo` copies.

## Risk appetite

- **Accepted:** code in a guest can do anything inside that guest, including becoming root.
- **Accepted:** the model trusts every account on the user's computers ([A1](../assumptions/trusted-computers.md)). For example, the user's other programs can control the workloads. They have the same rights.
- **Accepted:** a workload can send anything that it can read to any public address ([R8](../threats/data-sent-out-by-a-guest.md)). That includes a copied repository.
- **Accepted:** the server doesn't search the provider's answers for the credential ([A7](../assumptions/provider-keeps-the-credential.md)).

## Assumptions

The model rests on [seven assumptions](../assumptions/index.md).

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
