---
type: Term
title: brokered credential
x-afakt-id: 01mb4yed2cfc09y1pxb46y3zqc
description: A credential that the workload proxy adds to a workload's requests outside the virtual machine.
x-afakt-term-status: draft
tags: [credentials, workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T02:18:48Z"
---

A brokered credential lets every program of a workload use the requests that an entry of [`credentials`](../rfcs/0009-credential-brokering/rules.md) permits. The [workload proxy](afakt-workload-proxy.md) adds the value, which comes from a [secret](secret.md), outside the virtual machine. A [placeholder](../rfcs/0009-credential-brokering/rules.md#placeholders) is optional. It doesn't grant another right.

afakt doesn't put the value into the guest, but a site can [repeat it in an answer](../rfcs/0009-credential-brokering/requests.md#answers). For a `gitSigning` entry, [the server signs](../rfcs/0009-credential-brokering/signing.md#gitsigning), and the proxy doesn't add a value. A workload's model account isn't a brokered credential: it comes from the [LLM profile](llm-profile.md). The programs in use don't have this yet. The [new programs of RFC-0018](../rfcs/0018-module-layout/index.md) already add a GitHub token at `api.github.com`, in a proxy without a sandbox that speaks to the server without encryption. The [first version](../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) has only `githubPersonalAccessToken`, for GitHub's API.
