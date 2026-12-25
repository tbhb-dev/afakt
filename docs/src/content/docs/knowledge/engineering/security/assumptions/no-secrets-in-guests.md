---
type: Security Assumption
title: "No secrets in guests (A2)"
sidebar:
  order: 2
description: "The user doesn't paste or pipe secrets into a guest."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gswex6tkkdhypqjh0ep
x-afakt-label: A2
---

# No secrets in guests (A2)

The user doesn't paste or pipe secrets into a guest.

## If it's wrong

Hostile code in that guest can read them. It can then [send them to any public address](../threats/data-sent-out-by-a-guest.md).
