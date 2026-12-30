---
type: Fault
title: GitHub refuses the token for the private image
description: The server can't download afakt's private image, because GitHub's registry doesn't accept its token.
x-afakt-id: 01map78sswfx1bm5fb5jt6qfxq
x-afakt-fault-status: approved
generated:
  by: antigravity/gemini-helium
  at: "2026-12-25T09:10:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/private_test.go#TestPrivateFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSignIn"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPrivateImageRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/private.go
    names: [Fetch, failure]
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchPrivate, naming]
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [statusError, ErrRefused]
---

# GitHub refuses the token for the private image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

afakt's image with the agents is private. To download it, the server signs in to GitHub's registry as `tbhb-agent`, and gets status 401 or 403.

## Effect

The server can't download the image, so `create` and `run` can't start a workload from it, even if it's already in the cache. A named worker still starts agents from its computer's cache, because it doesn't ask the server or the registry. Running workloads aren't affected. Severity is 3, because a person has to create a new token or restore the account's access.

## Cause

Somebody has revoked the token, or taken the account's access to the package away. The registry's storage can also refuse a download, such as when its link has expired. An expired token isn't a cause. The server skips it.

Probability is 2, a guess, because nobody has seen it in use. Reproduced on a Mac with the committed tests, a stand-in registry, and a made-up token.

## Prevention

None.

## Detection

The pull fails with status 502, `ImageTokenRefused`, and `Check that tbhb-agent can read the package`. `create` and `run` show `image-token-refused`, with the image's name in front of the message. The server's log has `image-token-refused` too. They don't repeat the registry's answer, because that could contain the token.

If the server has no usable token, such as after its only one expired, the pull fails with status 422 and `ImageTokenMissing` instead.

## Handling

### What afakt does

The pull fails, and doesn't try with another token. It fails for an image in the cache too, because each pull reads the signature from the registry again. A refused sign-in stops the pull before any part of the image arrives. If only the storage refuses a download, the parts that arrived before stay in the cache.

### What to do

1. Run the command again. That's enough if only a download link had expired.
2. Check that `tbhb-agent` can read the package `afakt-workload-agents`. If it can't, restore its access.
3. If it can, [create a new token and store it in the server](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-packages-token-through-the-server). Replace `images` in the command there if a secret already has that name. The server uses the newest token.
4. Run the command again.

### Not built yet

Nobody has decided on a warning before the token ends.
