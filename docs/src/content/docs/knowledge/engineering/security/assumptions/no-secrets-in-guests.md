---
type: Security Assumption
title: "No secrets in guests (A2)"
sidebar:
  order: 2
description: "The user doesn't put secrets into a guest, by hand or in the history that they copy."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gswex6tkkdhypqjh0ep
x-afakt-label: A2
---

# No secrets in guests (A2)

The user doesn't put secrets into a guest, by hand or in a commit that they copy, or in that commit's history. `create --repo` copies the checked-out commit with its history, so also a secret in any earlier commit, even one that a later commit removed.

## If it's wrong

Hostile code in that guest can read them. It can then [send them to any public address](../threats/data-sent-out-by-a-guest.md).
