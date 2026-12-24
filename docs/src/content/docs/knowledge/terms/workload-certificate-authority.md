---
type: Term
title: workload certificate authority
x-afakt-id: 01mak23wfyfgx8esptrr630hh1
description: The authority that signs the proxy's certificates for one boot of a workload.
x-afakt-term-status: approved
tags: [gateways, credentials]
x-afakt-synonyms:
  - label: door CA
    status: deprecated
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [proxy certificate design](../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy) puts the signing key in the supervisor's memory until the virtual machine stops. In this design, software in the guest uses the authority's public certificate to verify the proxy, and the proxy receives short-lived certificates for allowed names. The model endpoint has certificate code, but afakt has yet to wire the authority into workload boot.
