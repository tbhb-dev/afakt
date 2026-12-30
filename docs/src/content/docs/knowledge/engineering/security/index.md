---
type: Index
title: afakt security
sidebar:
  label: Overview
description: Which attacks on local workloads and the webhook route the threat model covers, and which controls answer them.
tags: [afakt, security]
status: draft
updated: "2026-12-29"
---

# afakt security

`afakt workload --local` runs commands in a Linux virtual machine on a Mac or a Linux computer. afakt treats that guest as hostile, root included. Its guarantees rest on the host side of the virtual machine, whatever the guest does. The model also covers the route of `afakt-server` that takes [GitHub's webhooks](boundaries/webhook-sender-to-server.md).

- [Threat model](threat-model/): who attacks a local workload, and which threats the analysis found at each trust boundary. It follows the Open Worldwide Application Security Project (OWASP) MAESTRO playbook.
- [Controls](controls/): the controls in the code, each linked to the threats it answers.

These pages describe what the code does. The [architecture](../architecture/) describes the design.
