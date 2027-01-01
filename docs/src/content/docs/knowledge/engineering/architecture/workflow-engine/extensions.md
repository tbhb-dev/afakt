---
type: Architecture
title: Extension points
description: What an extension must tell the interpreter and the checker.
x-afakt-id: 01mb6kpv6rej4azqy2fg2cxhvk
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-31T22:36:26Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Extension points, order: 20}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Extension points

Suppose the agent service starts a review task and the workflow loses the reply. Can a retry launch a second agent?

Separate what an author writes from what the interpreter can control and what the service promises. A concise instruction for starting a review could use the same [core rules](core-language.md) as other calls.

## Who runs the work?

A Temporal Activity can finish while an agent still works.

Suppose a registered operation uses an Activity to submit the task to afakt. Alongside the input and result types, describe how a caller uses the task ID to observe a result or request a stop. Can the caller recover that ID if the first reply goes missing?

Compare that contract with running a shell command through the workload service. Both may need separate evidence that a workspace is safe to reuse. A process can acknowledge cancellation while a writer it started still holds the file open.

Should authors also be able to call a Temporal Activity directly? Try the same lost reply. An Activity name and a result type alone tell the checker little about what a second attempt can change.

## What can an expression do?

If the interpreter embeds a language such as Starlark, which functions can it call? Try a deterministic calculation with a limit on the work it can do. A function that starts a process would need to declare that effect even if it returns only a number.

## Workflow artifacts

A **workflow artifact** holds intermediate data that steps pass by reference. The reference identifies an immutable version. It lets the interpreter track the producer without reading the contents. On each read, the service checks access.

| Form | What the reference identifies | What a consuming step can request |
| --- | --- | --- |
| Serialized data | Encoded bytes, their encoding, and the schema of the value | A decoded value that satisfies the schema |
| File | The contents of one file | A stream or a file in the attempt workspace |
| Directory | A snapshot of the whole tree, including relative paths and the content of each file | A directory in the attempt workspace |

A directory reference pins the tree as a unit. Even if the producer adds a file later, a retry must see the original entries. For serialized data, use the encoding to decode the bytes and the schema to check the value. Before execution, a checker can compare declared schemas.

Steps can exchange data without publishing it. An afakt extension could [publish files for people to read](../artifacts/publishing.md) or import an [artifact version](../artifacts/model.md#versions) into a workflow. The extension would handle afakt's project ownership, permissions, and publication rules.

### Who chooses how to store serialized data?

Choose how to declare the value based on what the consumer needs.

- **Explicit artifact.** Even for small values, the consumer gets a reference it can forward without decoding the contents.
- **Automatic storage.** For an ordinary value, the runtime can store the bytes inline or externally. Consumers use the same expressions on the same declared type in either case.

Suppose a guard reads the number of failures in a test report. Adding detailed logs can push the report over a storage threshold. That change must preserve the guard decision. For an explicit artifact, expose the count alongside the reference so the workflow can branch without fetching the report.

Check [INV-012](invariants.md#check-execution-and-recovery) by changing the threshold between execution and replay. Replay must recover the original value and preserve the guard decision. If the stored bytes are unavailable, report that failure separately from an absent output or an explicit null.

### Who handles the contents?

| Contract | Input | Output |
| --- | --- | --- |
| Language | Bind a reference from workflow input or an earlier step | Expose a confirmed reference with its producer |
| Storage adapter | Open the exact version through the service after an access check | Confirm the stored content and recover the reference after a lost reply |
| Operation adapter | Decode a value, open a stream, or stage files in the attempt workspace | Store declared outputs before releasing the workspace and return their references |

The workflow storage adapter needs to identify the same logical write across deliveries. Acknowledgment loss after upload should lead to a lookup of that write. Running the operation again could repeat an effect.

### When should the worker stage input?

Bind the reference once per visit. A guard can inspect declared metadata and skip the work without a download. Otherwise the worker stages the content for that attempt. Keep the path local to the attempt. On retry, fetch the same version. Report an expired or inaccessible version instead of fetching the newest one.

For example, a verifier binds a reference to a patch from a build. On retry, another worker gets the same patch in a new workspace. A repair produces a new reference for the next verification visit. A checker can flag a route to verification that doesn't provide a patch.

How long should the store keep diagnostic files from a failed attempt? Can a reader inspect those files without a successful output?

## Where does policy come from?

Consider making [Cedar](../../../terms/cedar.md) part of the language. A checker could check the principal, action, resource, and context against a schema. An adapter could supply the policies and entity data. Which sources can the host trust, and how can a simulation select a fixed revision of each?

[Cedar returns a decision and diagnostics](https://docs.cedarpolicy.com/auth/authorization.html). Define separately how afakt handles errors and tells the caller about obligations, such as collecting a review. Can the workflow handle a refusal, an unavailable decision and each obligation it might receive?

Suppose a policy permits a launch and changes while the workflow waits. The checker can inspect every path to the launch request. The [service that acts](principles.md#keep-authority-with-the-service-that-grants-it) still has to check authority for the launch. Test that boundary by removing the workflow check and trying the request again.

## What can the checker assume?

Describe each extension once so an author can reuse its contract across workflows. Try these checks against the agent launch.

| Part of the contract | Question for the tool |
| --- | --- |
| Inputs and outcomes | Can a step use a task ID after a refusal? |
| Effects and identity | Which attempts refer to the same task? Can one task start two processes? |
| Possible transitions | If the caller sees a timeout, could the task still be running? |
| Assumptions and guarantees | How long must the service remember a request to prevent a second launch? |
| Simulation | Can a test delay the first reply until after the retry? |
| Conformance | Do the service records show a launch the model rules out? |

A simulator can choose one outcome for a test. A checker that claims a property for every allowed run must account for all outcomes the contract permits. If the contract says nothing about repeated launches, allow for duplicates in the analysis. Report which conclusions depend on a stronger promise. The checker can still flag a missing task ID.

Apply the same test to [event sources](events-and-waits.md) and policy sources. Which guarantees can the host enforce? Which assumptions must the author see beside a [verification result](checking-definitions.md)?
