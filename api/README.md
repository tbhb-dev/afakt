<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# API

This folder is the one source for the resources and operations of afakt's API. Look here before you add one. Each group of the server's API has its files in `api/server/<group>/v1`, and new operations go under `/api/v1/<group>`. Some paths that the server already has don't start with their group's name, such as `/api/v1/agent-launches`. Each folder has a README whose `title` and `description` say what it covers. The documentation site builds [its API pages](../docs/src/records/api.ts) from these folders, so don't write those pages by hand.

Put a file that more than one of the server's groups uses in `server/v1`, and one that the server shares with the guest or with events in `core/v1`. `server/v1` and `guest/v1` also still hold older files by the program that serves them. Move nothing out of them without a design that says where it goes.

## The groups of the new server

[RFC 0018](../docs/src/content/docs/knowledge/rfcs/0018-module-layout/api.md) moves each group to `api/<group>/v1`, with one YAML file for each component. `agents`, `common`, `models`, `secrets`, `system`, `worker`, `workers`, `workload`, `workloadproxy`, and `workloads` are there. The files above stay until the switch, and the site's pages still come from them. `admin` has the administration API. A program serves it only on a Unix socket of its own computer, so it isn't part of `openapi.yaml`. The pages of `worker` and `workload` come from their folders here, each with a `README.md` and a label in [the sidebar](../docs/src/content/docs/manual/reference/api/_sidebar.yaml).

`index.yaml` maps each path to its file in `paths/`. A schema, a response, and a parameter each have a file in `schemas/`, `responses/`, or `parameters/`, and the file's name is its component's name. `bazelisk run //api:generate` writes the types and the client into `sdk/go/<group>`, the server's interface into `internal/httpapi/<group>`, and the joined files, which Git ignores. The build refuses a YAML or JSON file of a group that the joined file lacks. Only `secrets/v1/data` is apart: it has the JSON Schema of the data of each secret type, under the type's name.

To add a group:

1. Write its files in `api/<group>/v1`, with a `BUILD.bazel` that calls `api_group` of [`defs.bzl`](defs.bzl). Name in `uses` each other group that a `$ref` leads to, apart from `common`.
2. Copy `oapi.cfg.yaml` and `BUILD.bazel` from the `workers` folders into `sdk/go/<group>` and `internal/httpapi/<group>`, and change the group's name in them. Gazelle writes the `go_library` again. Write each folder's package comment in its own `doc.go`.
3. Add `<group>/v1` to `_FOLDERS` and `<group>` to `_GROUPS` in [`BUILD.bazel`](BUILD.bazel).
4. Run `bazelisk run //api:generate`, then `bazelisk run //:gazelle_go`.
5. Add a test in `test/integration/api` that calls each operation through the generated server and client.

The page of `worker` comes from its folder here, and `workload` gets one with a `README.md` and a label in [the sidebar](../docs/src/content/docs/manual/reference/api/_sidebar.yaml).

Every answer has `Cache-Control: no-store`, and a refusal with 403 closes its connection. The package `internal/platform/httpserver` does both for every group, so no group's files or handlers have to repeat them.

For a streaming answer, use the generated method without the `WithResponse` suffix. Read from and close its `Response.Body`. For a streaming request, pass a reader to the generated `WithBody` method.
