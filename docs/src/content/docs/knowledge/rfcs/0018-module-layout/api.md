---
type: RFC Page
title: The API
description: Where the files of the API, the handlers that serve it, and its clients go, for the groups, the administration API, and the guest's API.
x-afakt-id: 01mb2tjb4cf8rrmkmsrnt32rga
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T06:45:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: The API, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The API

afakt has a public API, in groups such as `workloads`. It also has [an API for workers and one for workloads](#workers-and-workloads), an API for administration, and [one that the guest serves](#the-guest). For each one, the files are in `api/`. The client is apart from the code that serves it, in `sdk/` or, for the guest, in `internal/guestclient`.

## Files

```text
api/
  openapi.yaml              every group, joined
  common/v1/                components that more than one of these uses
  workloads/v1/             one folder like this for each group
    index.yaml              maps each path to its file
    openapi.yaml            the group, joined
    paths/  schemas/
  worker/v1/                what a worker calls, the same files as a group
  workload/v1/              what the host's side of a workload calls, the same files
  admin/v1/                 the same files
  guest/v1/                 what a guest serves, the same files
  events/v1/                JSON Schema
```

A person writes `index.yaml` and the files in the folders beside it, one component to a file. From those, the `redocly` bundler writes each `openapi.yaml`. Bazel doesn't have that bundler yet, so it comes in the first step of [the move](moving.md). It drops a file that `index.yaml` doesn't list without a word, and a test catches that. Git ignores the joined files. `api/openapi.yaml` joins the groups, and leaves the other APIs out.

Each path has its own file in `paths/`, and `index.yaml` points to it. A group also gets `responses/`, `parameters/`, `requests/`, `examples/`, or `links/` when it needs them.

## Workers and workloads

`workers` and `worker` are different APIs, and so are `workloads` and `workload`. The plural is a group of the public API, about a resource. The singular is the API that this kind of caller uses:

| Folder | Who calls | What for |
| --- | --- | --- |
| `workers/v1` | People and programs | List workers and change them |
| `worker/v1` | A worker | Report its state, claim an instance, and send its result |
| `workloads/v1` | People and programs | Create, list, and delete workloads |
| `workload/v1` | A workload's supervisor and proxy | The supervisor gets the credentials of its own workload and the network rules, and sends the audit records. The proxy sends model requests, then name lookups, requests for a signature, and telemetry |

`internal/httpapi` and `sdk/go` have the same four names.

- **Each caller [shows a proof](../0023-spiffe-identities/tokens-and-routes.md#the-proof-for-each-route).** The handlers of `workload` accept only a workload's token for the route's service. Those of `worker` accept a worker's certificate, with two exceptions. A join takes a join token and a [signed statement](../0023-spiffe-identities/joining.md#the-signed-statement), because the worker has no certificate yet. At a renewal, it shows the certificate, or a signed statement without one. In the first version, both APIs are on the server's Unix socket. Neither is below `/api/v1`.
- **Programs in a workload use the public API,** if the workload's spec has an `afaktAPI` entry. Until that's [built](../0023-spiffe-identities/changes-and-plan.md#steps), the proxy refuses `api.afakt.internal`. `af` calls [`api.afakt.internal`](../../engineering/architecture/workloads/network-egress.md#internal-names), which leads to the groups. The proxy sends those requests with a token for that API, and `workload/v1` doesn't repeat them. The token says only which workload such a request comes from, and never that a person sent it.
- **The proxy never passes a guest's request to `workload/v1` or `worker/v1`.** Whatever runs in the guest counts as hostile.
- **An object has one definition.** `worker/v1` refers to the `Worker` schema in `workers/v1`, and `workload/v1` to `Workload` in `workloads/v1`.
- **No request is there twice.** When a worker needs an ordinary object, it calls the public API with narrow rights. `worker/v1` has no copy of that request.

## Streams

| What moves | In OpenAPI | Written by a person |
| --- | --- | --- |
| A request and its answer | Their schemas | Nothing |
| Messages, one after another | `application/jsonl`, with `itemSchema` for each message | Reading a line, with a limit on its length |
| Bytes, such as a command's output or a forwarded port | `application/octet-stream`, with the frames explained in words | The code for the frames |

One `POST` can stream both ways. OpenAPI has no field for that, so the description of the operation says it.

**The stream of a command between a client and the server is a WebSocket,** because one connection has the input, the window's size, and the output, and the web UI's terminal can use it too. OpenAPI can't describe the messages of a WebSocket, so [the stream](../../engineering/architecture/workloads/command-execution.md#the-stream), on the page on command execution, describes them. The other streams stay as the table says, and so do all links between the server, the supervisor, the proxy, and the guest.

## Handlers

```text
internal/httpapi/
  workloads/
    oapi.cfg.yaml           reads api/workloads/v1/openapi.yaml
    gen.go                  StrictServerInterface
    handler.go              Deps, Handler, and RegisterHTTP
    handler_test.go
    workloads.go            the methods
  worker/  workload/        the same files
  admin/
  guest/                    the same files, for afakt-guest
```

A group isn't a module. It can draw from more than one, so its handlers are outside `internal/modules/`. `handler.go` declares what the group needs, in the types of each module's root:

```go
// internal/httpapi/workloads/handler.go
type Workloads interface {
	Get(ctx context.Context, id workloads.WorkloadID) (workloads.Workload, error)
}

type Deps struct{ Workloads Workloads }

func New(d Deps) (*Handler, error)

func (h *Handler) RegisterHTTP(mux *http.ServeMux)
func (h *Handler) RegisterWeb(routes webroutes.Registry) error // only what the browser can use
```

`cmd/` passes in a value with those methods, which it gets from the module's program package. Methods of the handler convert between the types of the API and of the module, and call. They don't make decisions. A group with more than one resource has a file for each. The group `system` has the server's health and version. It has no module, so its `Deps` take them from `internal/platform/health` and the program.

An error has the same `application/problem+json` body on each server, and `internal/platform/problemdetails` writes it with its trace ID. That package also has the two error handlers for a generated server: one for a request that doesn't decode, and one for an error from a method. Status codes for a package's own errors stay in that package. The check of a request against the API's schema stays, and an error about a request never quotes it.

### The guest

`api/guest/v1` is an ordinary HTTP API too. Only the workload proxy calls it, so its client is in `internal/guestclient`, outside `sdk/`.

The host never dials into a guest. Instead, the guest opens an encrypted connection to the proxy and then answers HTTP requests on it, with the handlers from `internal/httpapi/guest` that `cmd/afakt-guest` adds.

Everything shares that one connection. A program in the guest that connects to the network shows up as an event, and the proxy then opens a stream for its bytes. The proxy limits the size and time of an answer, because a hostile guest could go on without end.

## Clients

`sdk/` is outside `internal/`, so programs that aren't afakt's can import it too. It has one folder for each language. A person writes the shared part, and the build generates the rest.

```text
sdk/
  go/
    client.go               base URL, sign-in, and OpenTelemetry
    common/                 types from api/common/v1
    workloads/              oapi.cfg.yaml, gen.go
    worker/  workload/      client.go, oapi.cfg.yaml, gen.go
    admin/                  the same files
  ts/
    package.json
    src/
      client.ts             a wrapper around fetch
      index.ts              the client, and a namespace for each group
      workloads/gen.ts
  python/
    pyproject.toml
    src/afakt_sdk/
      client.py             a wrapper around an httpx client
      workloads/            generated
```

Nothing that `sdk/go` exports has a type from `internal/`, which another program couldn't name.

A folder has the name of its group, as in `/api/v1/<group>`. The APIs for workers, workloads, and administration each have a `client.go` of their own, since they're on other addresses. Only `sdk/go` has these three.

## One set of Go types

The build generates the Go types of a group once, in `sdk/go/<group>`. The `gen.go` in `internal/httpapi` has only the server's interface and imports them, so the server, the client, and the commands share one `Workload` type. Types from `api/common/v1`, such as the body of an error, are in `sdk/go/common`. For one of those, or a schema from another group, the generated code imports the type instead of making a second one. The guest's types are in `internal/guestclient`, and `internal/httpapi/guest` imports them.

Trials have generated and run this code with `oapi-codegen`, with the two packages and with streams of JSON lines in both directions. The `gen.go` of the server imports the group's types with a dot import. Because a joined file repeats each schema from another folder, the build gives the generator an [OpenAPI overlay](https://spec.openapis.org/overlay/latest.html) for each group, which says in which Go package such a schema already is. A program writes the overlay from the `$ref` lines, because the generator makes a second type for an entry that's missing, without a word. Groups can't take types from each other, because Go refuses the cycle. Whatever both need goes in `common/v1`.

For Go, a generate target writes each file into the tree, as it does for the types today. TypeScript differs. Its types come from the build each time and the tree doesn't have them, as [the web UI's design](../../engineering/architecture/web-ui/frontend.md) says. Planned operations have no client.

`sdk/go` is part of the repository's Go module, so another program that imports it also gets the server's long list of requirements. It can get a Go module of its own when somebody outside needs it.

## The written part

Beside sign-in, it has any stream that the generator can't produce. The client sends a request once. It repeats only a read, or an operation whose description allows a second request. After a lost answer to anything else, it says that the result is unknown. In a browser, [a session has two halves](../../engineering/architecture/web-ui/auth.md#the-halves-of-a-session): a cookie that the browser sends, and a key that the page sends as a header. `client.ts` lets its caller add headers and doesn't keep the key.

## Languages

| Language | Proposed tools | First user |
| --- | --- | --- |
| Go | `oapi-codegen`, which makes the types today | The command line programs and the `e2e` tests |
| TypeScript | `openapi-typescript` for types, `openapi-fetch` for calls | The web app |
| Python | `openapi-python-client` | None yet |

`sdk/python` comes with its first user. Approval of this RFC also approves Python for that folder, as [`language-choice-011`](../../../../../rules/engineering/language-choice.yaml#language-choice-011) requires.
