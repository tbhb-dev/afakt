---
type: RFC
title: The API's files
description: Proposed one YAML file for each OpenAPI component, in folders by group, joined into one document for each version of the API.
x-afakt-id: 01mb2j4mcxf71ssvcyjcewgx92
x-afakt-label: RFC-0014
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: withdrawn
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T02:09:29Z"
x-afakt-relations:
  superseded-by: [../../0018-module-layout/index.md]
tags: [api, code-generation]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The API's files

This RFC proposed putting each OpenAPI component of the server's API in its own YAML file, grouped under `api/server/<group>/v1/` and joined into one document for each version. It also proposed generating one Go package for each group, along with extra OpenAPI keywords, doc comment rules, a Gazelle extension, and Vale views.

[RFC 0018](../../0018-module-layout/index.md) settled the layout of the API before the operator approved this proposal. Only RFC 0018 gets updates for that layout:

| Part of the proposal | Status or page |
| --- | --- |
| The folders for the API's files | [The API](../../0018-module-layout/api.md#files) |
| One YAML component to a file | [The API](../../0018-module-layout/api.md#files) |
| The Go types | [The API](../../0018-module-layout/api.md#one-set-of-go-types) |
| The keyword `x-afakt-planned` | Never approved |
| The keyword `x-afakt-resource` | Never approved |
| Descriptions that turn into Go doc comments | Never approved |
| Gazelle's extension for the API files | Never approved |
| Vale's views for the API files | Never approved |

Whoever wants one of the unapproved parts proposes it again.
