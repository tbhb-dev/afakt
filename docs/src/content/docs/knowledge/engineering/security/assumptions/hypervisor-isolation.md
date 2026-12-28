---
type: Security Assumption
title: "Hypervisor isolation (A3)"
sidebar:
  order: 3
description: "The hypervisor isolates a guest from the computer and from other guests."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsweyptgd81nz76b5zr
x-afakt-label: A3
x-afakt-relations:
  relied-on-by:
    - ../boundaries/guest-to-virtual-machine-process.md
---

# Hypervisor isolation (A3)

The hypervisor isolates a guest from the computer and from other guests. [TB1](../boundaries/guest-to-virtual-machine-process.md) relies on it. The hypervisor is Apple's on a Mac. On Linux, it's Cloud Hypervisor with the kernel's KVM.

## If it's wrong

A guest can take over the virtual machine process. That process's sandbox alone then protects the computer.
