---
type: Term
title: VM image
x-afakt-id: 01majexb47fbxs5xww526ffc0n
description: The kernel, initial RAM disk, and base filesystem used to boot a workload virtual machine.
x-afakt-term-status: approved
tags: [images]
x-afakt-synonyms:
  - label: guest image
    status: deprecated
x-afakt-relations:
  distinct-from: [container-image.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-24"
---

afakt builds and signs this image. Today the host checks its digests and [not the signature](../engineering/architecture/workloads/vm-images.md#in-the-first-iteration). A [container image](container-image.md) supplies the files for work inside the guest.
