---
type: Term
title: SPIFFE Verifiable Identity Document
x-afakt-id: 01majexb46echvarn5jkemdnxq
description: A document that proves a workload identity in the Secure Production Identity Framework for Everyone.
x-afakt-term-status: approved
tags: [credentials]
sources:
  - resource: https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/
    title: SPIFFE concepts
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-23T22:03:54Z"
updated: "2026-12-23"
---

afakt plans for its server to [issue these documents](../rfcs/0023-spiffe-identities/index.md#parties-and-identities) as their authority, in both forms of the standard. An X.509-SVID is a certificate with a private key. The server and workers show one, and so does the workload proxy toward its guest.

A JWT-SVID is a signed JSON Web Token (JWT). Supervisors and workload proxies show one with each request to the server, and a token only works at the one service that it names. A worker also joins with a JWT-SVID.
