---
type: Security Assumption
title: "Registry serves published images (A4)"
sidebar:
  order: 4
description: "GitHub's container registry serves what afakt's CI published."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gswe9482zp2n5gq3tww
x-afakt-label: A4
x-afakt-relations:
  relied-on-by:
    - ../boundaries/command-to-registry.md
---

# Registry serves published images (A4)

GitHub's container registry serves what afakt's CI published. [TB5](../boundaries/command-to-registry.md) relies on it.

## If it's wrong

A guest boots from an image that someone else built ([R4](../threats/unpublished-image.md)).
