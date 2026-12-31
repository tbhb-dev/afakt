---
type: Term
title: artifact version
x-afakt-id: 01mb1byvz1ecvtc05v158nh9by
description: One state of an artifact with its files, which never changes.
x-afakt-term-status: draft
tags: [agents]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:10:00Z"
updated: "2026-12-29"
---

It has a number, an entry file that opens first, and a list of files with their digests. It also says who made it, and on which version it builds. The server refuses a new one that doesn't build on the newest version of the [artifact](artifact.md). Nobody has built it yet. See [Artifacts and versions](../engineering/architecture/artifacts/model.md#versions).
