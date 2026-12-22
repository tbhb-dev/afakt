---
type: Index
title: afakt security
sidebar:
  label: Overview
description: How the threat model describes attacks on afakt and which controls answer them.
tags: [afakt, security]
status: draft
updated: "2026-12-22"
---

# afakt security

afakt runs AI coding agents on text that nobody vets: repositories, issues, web pages, and tool output. Each agent runs in its own microVM. afakt treats that guest as hostile, root included. afakt's guarantees rest on the host side of the VM, whatever the guest does. The host processes that handle the guest run confined, so that taking one over gains an attacker little.

- [Threat model](threat-model/): who attacks afakt, and which threats the analysis found at each trust boundary. It follows the Open Worldwide Application Security Project (OWASP) MAESTRO playbook.
- [Controls](controls/): the controls in the design, each linked to the threats it answers.

The [architecture](../architecture/) covers the security structure itself, such as isolation between guest and host, the gateways, and fencing. These pages say what that structure defends against.
