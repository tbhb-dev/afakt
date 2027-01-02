---
type: Term
title: host
x-afakt-id: 01mb3sw61sey8tw1y4xc99nr5t
description: The computer that runs workloads, with their virtual machines, supervisors, and worker.
x-afakt-term-status: approved
x-afakt-everyday-word: true
tags: [deployment, workloads]
x-afakt-synonyms:
  - label: computer of the workload
    status: deprecated
  - label: workload's computer
    status: deprecated
  - label: worker's computer
    status: deprecated
  - label: computer of the worker
    status: deprecated
  - label: computer of a worker
    status: deprecated
  - label: computer of a workload
    status: deprecated
x-afakt-relations:
  distinct-from: [workload-guest.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

A host is the operating system and hardware that run a [worker](worker.md) and its workloads' supervisors and virtual machines. A host isn't a [workload guest](workload-guest.md), which is the Linux virtual machine running inside one workload. A site on the network has a host name, which isn't this term either. Use "the user's computer" only where prose means a person's own computer rather than the machine hosting a workload.
