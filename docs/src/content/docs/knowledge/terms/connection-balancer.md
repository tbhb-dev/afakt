---
type: Term
title: connection balancer
x-afakt-id: 01majrkvr6f2e9676ncyxgfw87
description: A TCP balancer that passes worker-server and supervisor-server connections to servers.
x-afakt-term-status: approved
tags: [deployment, connections]
x-afakt-synonyms:
  - label: link balancer
    status: deprecated
x-afakt-relations:
  distinct-from: [ingress-gateway.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

It passes the bytes through, so mutual Transport Layer Security (TLS) ends at a server. Client requests go to the [ingress gateway](ingress-gateway.md) instead. afakt plans it for hosted mode, but the balancer doesn't exist yet, and neither do the mutual TLS worker-server and supervisor-server connections. See the [deployment view](../engineering/architecture/07-deployment-view.md).
