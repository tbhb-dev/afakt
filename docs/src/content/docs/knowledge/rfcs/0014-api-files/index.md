---
type: RFC
title: The API's files
description: Proposes one YAML file for each OpenAPI component, in folders by group, joined into one document for each version of the API.
x-afakt-id: 01mb2j4mcxf71ssvcyjcewgx92
x-afakt-label: RFC-0014
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T02:09:29Z"
tags: [api, code-generation]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The API's files

## Summary

The files under `api/server/` become the one source of the API's operations and resources. Each OpenAPI component gets its own YAML file, in the folder of its group. A bundler joins them into one OpenAPI document, and the Go types, the clients, and the API's pages on this site come from them.

afakt hasn't built any of this. Today the types are JSON Schema files in `api/server/v1/`, with the paths in `api/server/v1/paths/`.

The layout is on this page. See also [checks and builds](checks.md) and [the move](moving.md).

## The folders

```text
api/
  core/v1/                  what more than one surface uses
  server/
    v1/
      index.yaml            ties the version together
      schemas/ ...          what more than one group uses
    <group>/v1/
      operations/
      schemas/
      responses/
      parameters/
      examples/
      requests/
      links/
  guest/v1/                 as today
  events/v1/                as today
```

Each file contains one component, and the file's name is the component's name. A schema's file has the name of its type, such as `LLMProfile.yaml`. An operation's file has its `operationId`, such as `listLLMProfiles.yaml`.

| Folder | What a file contains |
| --- | --- |
| `operations/` | An operation object: one method on one path |
| `schemas/` | A schema |
| `responses/` | A response object |
| `parameters/` | A parameter object |
| `examples/` | An example object |
| `requests/` | A request body object |
| `links/` | A link object |

A component name is unique among its kind in the whole version of the API, not only in its group, because the bundled document has one list for each kind.

## Groups and paths

A group is one part of the server, such as `workloads` or `secrets`. The API's pages have the same groups. Under each group, resources and operations are two separate lists, with a link from each resource to the operations that return it.

The version comes first in a served path, and the group second: `/api/v1/<group>`. A second version gets its own `index.yaml` and its own document.

`index.yaml` maps each path and method to the file of its operation:

```yaml
openapi: 3.2.0
info: {title: afakt, version: v1}
paths:
  /api/v1/workloads/{id}:
    get: {$ref: ../workloads/v1/operations/getWorkload.yaml}
```

OpenAPI has no `$ref` in place of a whole operation. The bundler resolves it, and `index.yaml` has a small schema of its own.

## Go types

Each group's folder becomes one Go package, much as the Kubernetes API does it. The domain keeps types of its own, and code converts between the two at the edge. `api/server/workloads/v1/` is `go.tbhb.dev/afakt/api/server/workloads/v1`. Its package `workloadsv1` has types such as `Workload`, `WorkloadSpec`, and `WorkloadStatus`. Nobody writes its `types.gen.go` by hand: the group's schema files are the source.

Each request body, response, and resource is a named schema in `schemas/`, so each has a Go type, and a file in `requests/` or `responses/` points at one. A request body has the name of its operation with `Request` at the end, such as `CreateWorkloadRequest`. A response that's more than one resource alone ends in `Response`, such as `ListWorkloadsResponse`. When a response is only the resource, it uses the resource's type.

A group can use what `core` and `api/server/v1/schemas/` share, and other groups. In a bundled document a `$ref` no longer shows its folder, so `apigen` looks up each component's group by its name. For each group it writes the input of `oapi-codegen`. There, a reference into another package gets `x-go-type` and `x-go-type-import`, so the generated file imports that package by a readable name, such as `workspacesv1`. The published documents keep their `$ref`s. Go refuses import cycles, so no two groups use each other. Where two would, the type moves to the shared folder, or one resource keeps only the other's ID.

### Doc comments

Each description serves both the API's pages and Go, so it has to read well in the two places. It starts with `A`, `An`, `The`, `What`, `When`, `Where`, `Why`, `How`, or `Whether`. The pages show it as written. For Go, `apigen` puts the name and a verb in front:

| Description | Doc comment |
| --- | --- |
| A program that runs in a VM. | `Workload is a program that runs in a VM.` |
| Whether it has ended. | `Done reports whether it has ended.` |

A description is plain text, because a Go doc comment shows Markdown links and headings as they're typed.

## Keywords that afakt adds

| Keyword | On | What it does |
| --- | --- | --- |
| `x-afakt-audit` | An operation | What the call writes to the audit record, as today |
| `x-enum-varnames` | A schema | Names the Go constants of an enum, as today |
| `x-afakt-relations` | A schema or a field | Links to records of this knowledge base |
| `x-afakt-resource` | A schema | Marks a resource, which the API's pages list |
| `x-afakt-planned` | An operation | Marks an operation that the server doesn't serve yet |

With `x-afakt-planned`, a design can add an operation before the server has it. The API's pages show it as planned. The generated document for clients leaves it out, so that no client gets a call that fails. The change that serves the operation removes the keyword.

## Open questions

Each has a proposed answer.

| Question | Proposed |
| --- | --- |
| Where do schemas go that the server, the guest, and the events share? | `api/core/v1/`, beside the surfaces and not under `server/` |
| Which groups take workers, LLM profiles, and the server's status? | `workers`, `models`, and `system`. Image pulls go to `workloads` |
| Which groups take agent launches, the results of a start, workers' reports, and a workload's content? | `agents`, `workloads`, `workers`, and `workloads` |
| Do the paths that the server has today change to fit `/api/v1/<group>`? | Yes, after the move, such as `/api/v1/llm-profiles` to `/api/v1/models/llm-profiles` |
| Do the guest's and the events' schemas get one file for each component too? | Not with this move. Neither is an HTTP API that OpenAPI describes. Each needs a bundle of its own kind |
