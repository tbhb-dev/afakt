---
type: Term
title: trust domain
x-afakt-id: 01majw4zxyf8qtbfjyecvv51ka
description: The SPIFFE namespace identifying one deployment.
x-afakt-term-status: approved
tags: [connections, deployment]
sources:
  - resource: https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/
    title: SPIFFE concepts
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

Each [SPIFFE Verifiable Identity Document](spiffe-verifiable-identity-document.md) names a party inside one. afakt plans for an operator to set the name once and never change it. Without a choice, the server is to make one from the deployment's ID. afakt doesn't issue these identities yet. See [workload identity](../engineering/architecture/workloads/identity.md).
