---
type: Security Assumption
title: "Hypervisor isolation (A3)"
sidebar:
  order: 3
description: "Apple's hypervisor isolates a guest from the Mac and from other guests."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsweyptgd81nz76b5zr
x-afakt-label: A3
---

# Hypervisor isolation (A3)

Apple's hypervisor isolates a guest from the Mac and from other guests.

## If it's wrong

A guest can take over Apple's virtual machine process. That process's sandbox alone then protects the Mac.
