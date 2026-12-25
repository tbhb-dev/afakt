---
type: Fault
title: GitHub refuses the token for the private image
description: The server can't download afakt's private image, because GitHub's registry doesn't accept its token.
x-afakt-id: 01map78sswfx1bm5fb5jt6qfxq
x-afakt-fault-status: draft
generated:
  by: antigravity/gemini-helium
  at: "2026-12-25T09:10:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestPullImageFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSignIn"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [PullImage, pullFailure]
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [statusError, ErrRefused]
---

# GitHub refuses the token for the private image

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

afakt's image with the agents is private. To download it, afakt signs in to GitHub's registry as `tbhb-agent`, and gets status 401 or 403.

## Effect

No new workload starts from the private image, even if the image is already in the cache, because each pull reads the signature from the registry again. Running workloads aren't affected. Severity is 3, because a person has to create a new token or restore the account's access.

## Cause

The token has expired. Somebody can also have revoked it, or taken the account's access to the package away. A download link of the registry's storage that expires gives the same error. Probability is 3. That's a guess, because each token expires at some point. Reproduced on a Mac with the committed tests, whose registry is a stand-in and whose tokens are made up. No command of afakt calls the function yet.

## Prevention

None. afakt doesn't warn before the token ends.

## Detection

The pull fails with `image-token-refused`, in afakt's own words, because the registry's answer could repeat the token.

## Handling

### What afakt does

The pull fails, and doesn't try with another token. If the registry refuses the sign-in, no part of the image arrives. If only its storage refuses a download, the parts that arrived before stay in the cache.

### What to do

Check that `tbhb-agent` can read the package `afakt-workload-agents`. If it can, create a new token for it with only the scope `read:packages`.

### Not built yet

The plan is that the server stores the token as a secret and passes the error on with these steps. No command or route does that yet.
