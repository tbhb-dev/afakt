---
type: Security Assumption
title: "Provider keeps the credential to itself (A7)"
sidebar:
  order: 7
description: "The model provider never sends the user's credential back in an answer."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcm0eykt17rfsy6emp6b
x-afakt-label: A7
---

# Provider keeps the credential to itself (A7)

The model provider never sends the user's credential back in an answer.

## If it's wrong

The workload gets the credential, because the server passes on each answer unchanged. Hostile code there can then use it from anywhere, until the user revokes it.
