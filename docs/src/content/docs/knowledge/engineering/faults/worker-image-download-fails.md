---
type: Fault
title: A worker can't get the private image from its server
description: The server can't pull afakt's private image, or the download to a named worker fails.
x-afakt-id: 01mb5az7yhfyars7nwj65pvg4r
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T06:00:37Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/afaktserver/images_test.go#TestImageFailureShows"
    shows: stand-in
  - test: "internal/modules/workloads/afaktserver/images_test.go#TestImageDamaged"
    shows: stand-in
  - test: "cmd/afakt-server-next/workerapi_image_test.go#TestWorkerAPIImageFileCutOff"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/images.go
    names: [fetchServed, pullServed, servedReason]
  - file: internal/modules/workloads/internal/app/image_pull.go
    names: [Poll, Fetch, Check]
  - file: internal/httpapi/worker/images.go
    names: [pullFailure, fileFailure]
---

# A worker can't get the private image from its server

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 2 | 3 | 6, critical | Reproduced | Stand in |

A named `afakt-worker-next` takes [afakt's private image](../architecture/workloads/container-images.md#a-named-worker-gets-the-image-from-its-server) from `afakt-server-next`, which pulls it from the registry. The worker gets it over the worker API, which needs the worker's certificate and the API's address from its join. The pull and the transfer can both fail.

## Effect

The instance doesn't start, and it waits for another try. Workloads with a public image, and running workloads, aren't affected. Severity is 2, because work stops until the cause is gone, without a loss.

## Cause

- The server has no usable GitHub packages token. This is the likeliest one, because a new server has none.
- The registry [refuses the token](image-token-refused.md), [doesn't answer](image-registry-unreachable.md), or the image has [no valid signature](image-not-signed.md).
- The server's or the worker's disk is full.
- The transfer to the worker breaks off, or a file arrives with other content than the manifest names.
- The worker's certificate ends during a transfer, or somebody removes the worker. The server then sends no more of the file.
- The server restarts between the pull and a transfer, so that it no longer has the list of the image's files.
- The image has no build for the worker's processor. `create` refuses such an image when no registered worker has a fitting processor, so this happens with a worker that registered later. It also happens when the workers differ in their processors.

Probability is 3, a guess. Reproduced with the committed tests, which use a stand-in for the registry, and with a real server and worker on Linux without a token, at `bb5b71805`. Nobody has tried a pull with a real token, a full disk, or a server restart during a transfer.

## Prevention

Before it takes a workload with this image, the server [checks](../architecture/workloads/container-images.md#a-named-worker-gets-the-image-from-its-server) the token, the image, and the processors of the registered workers. With a missing or refused token, `create` fails at once, and no instance waits. Later changes still end here, such as a revoked token.

## Detection

`workload run` writes a line to standard error for each try:

```text
warning: worker trial didn't take the workload: ImageTokenMissing: the server has no usable GitHub packages token. Store one with afakt-next secret create github-packages-token NAME. The server tries again.
```

`workload view` shows the same as `Refusal` and `Refusal message`. The reason is `ImageTokenMissing`, `ImageTokenRefused`, `ImageNotSigned`, `ImageNotFound`, `ImagePullFailed`, or `DiskFull`. The server's log has `private image not pulled`, and the worker's log has `the worker doesn't take an instance`.

For an image without a build for the worker's processor, the reason is only `ImagePullFailed`, with a message about the registry or the download, so it reads like a failure of the network. To tell the two apart, compare the worker's `architecture` label with the platforms in the image's index.

## Handling

### What afakt does

The worker refuses the instance and gives the reason. After a minute, the server tries again. Each failure makes the wait longer, up to ten minutes. Files that arrived whole stay in the worker's cache. The next try skips them. A damaged or partial file never gets its name in the cache.

One case ends the instance as `failed`: the registry doesn't have the image.

### What to do

1. Read the reason with `workload view`.
2. For `ImageTokenMissing` or `ImageTokenRefused`, store a new token on the server with `secret create github-packages-token NAME`.
3. For `DiskFull`, or a message that the disk is full, free space on the server, or on the worker.
4. For an image without a build for the worker's processor, stop the workload, and create it with an image that has one.
5. Otherwise, wait for the next try, or stop the workload with `workload stop`.

### Not built yet

A command that pulls the image ahead of time.
