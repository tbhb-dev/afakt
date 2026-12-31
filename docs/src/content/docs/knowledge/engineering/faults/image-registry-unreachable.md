---
type: Fault
title: The image registry doesn't answer
description: A new workload can't get its image, unless the image is on the Mac and the command names it by digest. afakt's private image always needs the registry.
x-afakt-id: 01maff46vafx3rfw6vpayme9wk
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestRegistryFails"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLaunchLog"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestImageStageFails"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/fetch_test.go#TestFetchCore"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/archive_test.go#TestArchiveFromCache"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageDigestCachedOffline"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPinnedImageGone"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/private_test.go#TestPrivateFailure"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/vmimage/digest_test.go#TestDigestUnreachable"
    shows: stand-in
  - test: "internal/modules/workloads/afaktserver/options_test.go#TestUnresolvedImageRecordsNothing"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [resolve, ask, unanswered]
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [Unreachable]
  - file: internal/adapter/outbound/vmimage/image.go
    names: [cachedDescriptor]
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchVM, fetchContainer]
  - file: internal/adapter/outbound/vmimage/private.go
    names: [Fetch, failure]
  - file: internal/modules/workloads/internal/adapters/vmimage/digest.go
    names: [Digest]
  - file: internal/modules/workloads/internal/app/workload_create.go
    names: [imageDigest]
---

# The image registry doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Retry | 2 | 3 | 6, critical | Read in code | Stand in |

Each workload needs two images. The VM image belongs to the installed afakt, which knows its digest. The container image is afakt's own or the one from `--image`. For a container image with a tag, such as `latest`, `create` and `run` ask the registry for the current digest.

## Effect

No new workload starts from an image with a tag, though that image may already be on the Mac. That includes a `create` without `--image`. Running workloads aren't affected. Severity is 2.

With `afakt-next`, the server asks instead, once, when somebody creates a workload from an image with a tag or without `--image`. Without an answer, it doesn't record a workload. A workload that already exists keeps its digest, so it doesn't need the registry for that again. Its worker still needs the registry unless it has the image.

## Cause

No network, or a registry outage. Probability is 3, a guess, because laptops are often offline.

A registry can also answer that it no longer has the VM image of an older afakt. That stops new workloads too, but only on a Mac without a copy.

## Prevention

- **The VM image** boots from the cache without the registry, once it's there.
- **A container image by digest** does too, such as `--image debian@sha256:` with the rest of the digest.
- **A container image by tag** always needs the registry.
- **A pull of afakt's private image** always needs it too, even by digest, because the server checks the signature again each time. The check also needs the public keys of `sigstore`. The server saves a copy of them, and uses it while it's valid. `create` and `run` get the image through the server, so each start from it needs the server and the registry. A named worker reads only its computer's cache, and doesn't ask the registry for this image.

## Detection

`create` fails with the error `image-registry-unreachable`. The message has the registry and the reason. `run` returns 125. If afakt resolved the image before, the error has `the registry can't be reached`, and says that `afakt doesn't work offline yet`. When an agent launch on a worker fails this way, the worker's log has `agent workload didn't start` with this error.

These count as this fault:

- No connection: `the connection failed` or `connection refused`
- A failed lookup of the host name: `the host name lookup failed`
- A certificate that isn't trusted: `the TLS certificate isn't trusted`
- The status 408, 429, or any from 500 on: `the registry answered`, with the status
- 30 seconds without data, when afakt asks which image a name stands for: `no data arrived within the time limit`

`afakt-next workload create` and `run` fail with this message, which has the image as written, and `run` returns 125. The server's log has the reason, after `couldn't resolve an image to a digest`.

```text
error: image-not-resolved: the server can't resolve the image registry.invalid/tools:v1 to a digest: the registry can't be asked, so try again once it answers
```

A registry that refuses the image, or doesn't have it, did answer. That's an error of the kind `failure`.

For a missing VM image, the error is `the registry no longer has the VM image that this afakt boots`, with its name and `install a newer afakt`.

For a pull of the private image, the server's answer has the code `image-pull-failed`, and `create` and `run` show it. Only the server's log has the reason, such as `image-pull-failed: the registry or the download failed`, `image-pull-failed: Sigstore's trusted root can't be loaded`, or, for a registry that doesn't answer in time, `image-pull-failed: the transfer was interrupted or damaged`.

## Handling

### What afakt does

`create` and `run` make at most three tries, with a short wait between them. If a registry takes requests but doesn't answer them, that takes about 90 seconds. Then the command fails. For a container image by tag, it doesn't use the saved image. An agent launch on a worker fails after the same tries, as `failed` with `workload-not-started`, and the worker doesn't start it again.

The server of `afakt-next` makes at most three tries too, and gives up after 20 seconds. With an image by digest, it asks nobody.

If a later try works, the workload's log has a line for the start of the fault and one for its end. A failed `create` deletes that log.

### What to do

Wait for the network, then run the command again. For a certificate that isn't trusted, look for a proxy or a filter that replaces it. A missing VM image needs a newer afakt. If an agent launch failed, send its request again once the network is back.

If both images are on the Mac, you don't have to wait, except for afakt's private image: use `--image NAME@sha256:...` with the digest that the error names if afakt resolved the tag before. Without `--image`, the name is `ghcr.io/tbhb-dev/afakt-base-alpine`.

### Not built yet

The plan is that `create` also works without the registry if the images are on the Mac, even with a tag. With the option [`--offline`](../architecture/workloads/vm-images.md#on-a-persons-machine), it won't use the network at all.
