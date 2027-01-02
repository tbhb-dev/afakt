---
type: RFC Page
title: Publishing and setup
description: Defines trusted publishing, first release approval, and withdrawal on npm.
x-afakt-id: 01mb9gtyv5f9rs98gcbh87eybp
generated:
  by: codex/gpt-6
  at: "2027-01-01T20:58:56Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Publishing and setup, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publishing and setup

## Who can publish

Use npm trusted publishing from a GitHub-hosted Linux runner in the public afakt repository. npm requires Node `22.14.0` or later and npm `11.5.1` or later for trusted publishing. The public repository and public package qualify for npm's automatic signed provenance when the manifest's repository URL matches the case-sensitive GitHub repository URL. Verify the attestation and digest against the expected source and workflow. Routine releases use short-lived credentials issued for the job. [Trusted publishing](https://docs.npmjs.com/trusted-publishers/), [generating provenance statements](https://docs.npmjs.com/generating-provenance-statements/)

Pin Node, the npm command, pnpm, and Bazel to reviewed exact versions, and pin GitHub actions to commit SHAs. Use Bazel for package assembly, pnpm with a frozen lock for workspace inputs, and the npm command for packing, registry queries, and uploads. Check the npm version before allowing writes. Turn caching off on release runners. Give only the publish job `id-token: write` and restrict it to the approved workflow and protected ref. The job checks the saved files and uploads them with lifecycle scripts off. [GitHub Actions permissions](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#permissions), [npm publish](https://docs.npmjs.com/cli/v11/commands/npm-publish/)

## Operator setup

1. Approve the RFC and first public release. In npm, confirm publish access and two-factor authentication for `@afakt/` and check which package names already exist. Confirm the package files, licenses, and README checks passed and review the public provenance record requirements. [npm scoped package guide](https://docs.npmjs.com/creating-and-publishing-scoped-public-packages/), [generating provenance statements](https://docs.npmjs.com/generating-provenance-statements/)
2. In GitHub, protect `main` and the publish workflow through the repository's review rules. Create an `npm` environment restricted to `main`, and use it in `npm-release.yml`. Keep the workflow's publish job limited to checked commits from that branch and require explicit approval of the first release. Turn automatic writes off during setup. [GitHub deployment environments](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)
3. For each absent package, npm's documented trusted publisher setup starts from an existing package's settings. Staging a new name also creates a public placeholder, `0.0.0-stage`. To give the first usable version signed provenance, approve a one-time, manually dispatched bootstrap job from `main`. Put a short-lived npm token with read and write access for the `@afakt` package scope and permission to bypass two-factor authentication for publishing in a protected bootstrap environment. Expose it only to the publish step and upload the approved tarballs dependency-first with `--access public --provenance`. Verify signatures, then revoke the credential and remove the secret and bootstrap job. An existing package can proceed directly to trusted publishing. [Trusted publishing](https://docs.npmjs.com/trusted-publishers/), [staged publishing](https://docs.npmjs.com/staged-publishing/), [npm token permissions](https://docs.npmjs.com/creating-and-viewing-access-tokens/), [signed first publication](https://docs.npmjs.com/generating-provenance-statements/#publishing-packages-with-provenance-via-github-actions)
4. For each package on npm, open Settings, then Trusted publishing. Select GitHub Actions and enter the repository owner and name, the filename `npm-release.yml`, and environment `npm`. Allow direct publish and leave dist-tag management off. Create the binding when the next package release is ready and dispatch that release from `main`. npm expires a new binding that goes two days without a successful publish. [Trusted publisher configuration](https://docs.npmjs.com/trusted-publishers/#configuring-trusted-publishing)
5. Verify the first trusted publish for each package through its npm provenance record and an artifact signature check with `npm audit signatures` after install. In npm package settings, select **Require two-factor authentication and disallow tokens** for publishing access. Revoke unused automation credentials and enable unattended releases from checked pushes to `main`. [Publishing access](https://docs.npmjs.com/trusted-publishers/#recommended-restrict-token-access-when-using-trusted-publishers), [verifying provenance](https://docs.npmjs.com/generating-provenance-statements/#verifying-provenance-attestations)

## Withdraw a version

Pause the release workflow. The operator deprecates the exact bad version and any versions that pin it. Warn users and link to the replacement when available. If `latest` points to a bad version, move it to the last known-good version whose dependencies are safe. If there is none, leave installs with the deprecation warning until afakt publishes a fix. Record the reason and release the fix at a higher version. Deprecation leaves the version downloadable. New installs that follow the tag get the version it points to. Version ranges, lockfiles, caches, and existing installs can still select or contain the bad version. [Deprecation](https://docs.npmjs.com/deprecating-and-undeprecating-packages-or-package-versions/), [npm dist-tag](https://docs.npmjs.com/cli/v11/commands/npm-dist-tag/)

Reserve version removal for operator-approved emergencies that meet npm's policy. npm considers package age, dependents, downloads, and ownership. Removing every version can delay another release by 24 hours. npm never accepts the same version number again. The public provenance log and downloaded copies remain. [npm unpublish policy](https://docs.npmjs.com/policies/unpublish/), [npm provenance](https://docs.npmjs.com/generating-provenance-statements/)
