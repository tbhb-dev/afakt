---
type: RFC Page
title: Versions and releases
description: Defines version changes, publish order, and recovery from a partial release.
x-afakt-id: 01mb9gtyvce4ktkwy4ars1tse8
generated:
  by: codex/gpt-6
  at: "2027-01-01T20:58:56Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Versions and releases, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Versions and releases

## Versions and dependencies

Start each package at `0.1.0`. The manifest on `main` holds the intended version. Include a reviewed bump and a short release note in the change that alters package files or metadata. Raise the patch for a compatible fix and the minor for a feature or a break below `1.0.0`. From `1.0.0` onward, use major for a break, minor for a compatible feature, and patch for a fix. Record interface changes in the notes and update affected workspace consumers in the same change. CI refuses changed package inputs with an unchanged version. [Semantic Versioning](https://semver.org/), [release architecture](../../engineering/architecture/release-management/releases.md#versions)

Use workspace links in the checkout. In the packed manifests, use exact released versions for internal runtime dependencies. pnpm documents rewriting `workspace:*` to the target version during packing. Check the resulting manifests and include a patch bump for every dependent whose pin changed, propagating through the whole graph. Check the current edges by package name. Tokens come before UI, theme, and D2. Links comes before as-markdown, D2, and sidebar. Theme comes before sidebar. Reject cycles and dependencies on private workspace packages. [pnpm workspace packaging](https://pnpm.io/workspaces#publishing-workspace-packages), [current manifests](https://github.com/tbhb-dev/afakt/tree/5da1156c1d9b96ce92da527fcde0344978ea57d8/design/packages)

## Run and recover

1. On each push to `main`, check out the exact commit that started the run. Wait for its required checks, then reconcile all intended versions with the registry. Ignore changes that leave package inputs and versions unchanged. Keep one active release and let newer pushes replace the pending run. A skipped pending run's package changes remain in the newest revision. A registry error counts as unknown, so wait for a definitive result. [GitHub Actions concurrency](https://docs.github.com/en/actions/concepts/workflows-and-actions/concurrency)
2. Build and test the whole batch before its first upload. Save the tarballs and a manifest with names, versions, integrity digests, dependencies, source commit, and check results. Keep the files until the batch finishes or the operator closes it. Use separate jobs for package build and registry writes. Check the saved files against their digests before publishing.
3. Upload dependency-first with `latest` as the only release tag. Before each upload, confirm that its exact internal dependencies are available and eligible for release. Confirm that the new version advances the tag. Verify the digest, provenance, and tag of each published version before releasing its dependents. A batch can be partly public. Each published dependent can resolve every required version. [npm publish](https://docs.npmjs.com/cli/v11/commands/npm-publish/), [npm dist-tag](https://docs.npmjs.com/cli/v11/commands/npm-dist-tag/)
4. On failure, stop the batch and record what's out and what's waiting. For a lost response, read npm before retrying. Continue past a matching version with matching evidence. Stop on a digest mismatch, missing provenance, or a refused permission and require operator action. Retry a missing upload from the saved tarball in a rerun for the same source commit. Keep a durable record of unfinished batches so later pushes wait for recovery. If the bytes need to change or the workflow loses the tarball, close the incomplete attempt and bump the affected versions and their dependents. Never reuse a version from an abandoned batch or move `latest` backward during a retry. [Publication attempts](../../engineering/architecture/release-management/publishing.md#attempts)

Release CI uses frozen dependency locks and enforces the five-day cooldown in pnpm and Renovate. Only the first fixed version of a published high or critical advisory can skip it. Fresh registry versions can take time to become eligible for consumers who opt into a cooldown. The prepublication tests use local tarballs for the batch while retaining the wait for registry dependencies. [TypeScript dependency rules](../../../../../rules/engineering/typescript/layout.yaml), [dependency rules](../../../../../rules/engineering/dependencies.yaml), [pnpm settings](https://pnpm.io/settings#minimumreleaseage)
