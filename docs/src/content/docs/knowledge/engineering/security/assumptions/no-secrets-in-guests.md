---
type: Security Assumption
title: "No secrets in guests (A2)"
sidebar:
  order: 2
description: "The user doesn't put secrets into a guest, by hand or in a commit that they copy."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gswex6tkkdhypqjh0ep
x-afakt-label: A2
---

# No secrets in guests (A2)

The user doesn't put secrets into a guest, by hand or in a commit that they copy. `create --repo` copies every file of the checked-out commit, also one with a secret in it.

## If it's wrong

Hostile code in that guest can read them. Without an LLM profile, it has no network to send them over. With one, it can [send them to the model provider](../threats/data-sent-to-the-model-provider.md).
