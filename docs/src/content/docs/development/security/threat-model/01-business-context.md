---
type: Threat Model
title: "Business context"
sidebar:
  order: 1
description: What local workloads are for, who uses them, the data they handle, the risks accepted and the assumptions the model rests on.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 1: Business context

This phase follows MAESTRO's business context analysis (playbook 06, phase 1).

## Summary

| Field | Value |
| --- | --- |
| Application | `afakt workload --local` |
| Business domain | Software development: a disposable Linux machine for commands that the user doesn't want to run on the Mac |
| Data classification | Internal. A guest contains what the user types into it and what its commands write |
| Regulatory requirements | None |
| Criticality | Low |
| User base | One person, at a terminal on their own Mac |
| Agent type | None. The user can start an agent by hand, and afakt treats it like any other program |
| Autonomy level | None |

## Impact of an attack

- **The user's Mac.** This is the worst case. The `afakt` command and the supervisor run with all the rights of the user's account. Code that takes one of them over can read the user's files and act with their credentials.
- **The workload.** An attacker inside the guest controls everything in it. The user can delete it and create another.

## Security requirements

- **The virtual machine is the security boundary.** A finding matters if it's a way out of the guest. The way out can lead to the Mac or another workload, or to a network.
- **A stop works without the guest's help.**
- **afakt gives the guest no credential.**

## Risk appetite

- **Accepted:** code in a guest can do anything inside that guest, including becoming root.
- **Accepted:** other processes of the user's own account can control the user's workloads. They already have the user's rights.

## Assumptions

| ID | Assumption | Impact if wrong |
| --- | --- | --- |
| A1 | One person uses the Mac account that runs afakt | Someone else could control that person's workloads |
| A2 | The user doesn't paste secrets into a guest | Hostile code in that guest can read them, though it has no network to send them over |
| A3 | Apple's hypervisor isolates a guest from the Mac and from other guests | A guest can take over Apple's virtual machine process. That process's sandbox alone then protects the Mac |
| A4 | GitHub's container registry serves what afakt's CI published | A guest boots from an image that someone else built (R4) |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
