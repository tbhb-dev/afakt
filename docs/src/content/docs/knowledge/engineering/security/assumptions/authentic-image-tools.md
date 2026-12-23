---
type: Security Assumption
title: "Authentic image tools (A6)"
sidebar:
  order: 6
description: "The user's command path leads to the real versions of the tools that fetch and check images."
tags: [afakt, security, threat-model]
status: deprecated
updated: "2026-12-23"
x-afakt-id: 01mafd76exfgpr9kfdq368drq2
x-afakt-label: A6
x-afakt-relations:
  relied-on-by:
    - ../boundaries/command-to-registry.md
---

# Authentic image tools (A6)

The user's command path leads to the real versions of the tools that fetch and check images. [TB5](../boundaries/command-to-registry.md) no longer relies on this: `afakt` fetches and checks images itself, and starts no program for it.

## If it's wrong

Nothing happens to the images. Earlier versions found `oras`, `jq`, `tar`, and `shasum` through `PATH`, and another program with one of those names ran with the user's rights.
