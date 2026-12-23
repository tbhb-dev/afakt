---
type: Security Assumption
title: "Authentic image tools (A6)"
sidebar:
  order: 6
description: "The user's command path leads to the real versions of the tools that fetch and check images."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafd76exfgpr9kfdq368drq2
x-afakt-label: A6
x-afakt-relations:
  relied-on-by:
    - ../boundaries/command-to-registry.md
---

# Authentic image tools (A6)

The user's command path leads to the real versions of the tools that fetch and check images. [TB5](../boundaries/command-to-registry.md) relies on it.

## If it's wrong

The tools are `oras`, `jq`, `tar`, and `shasum`, which `afakt` finds through `PATH`. Another program with one of those names runs with the user's rights, and can pass an image that fails its check.
