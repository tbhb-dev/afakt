---
type: Guide
title: Dependencies
description: What a third-party dependency has to meet before afakt uses it, and how to add, pin, update, and scan it.
x-afakt-id: 01mamewh7ben3vyg8jt1k9ga52
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:25:52Z"
---

# Dependencies

The [rules for dependencies](../../../../../rules/engineering/dependencies.yaml) say what a dependency has to meet. This page says which rules apply when, and what counts as evidence.

## Which rules apply

The rules for choosing are stricter for some dependencies:

- **Everything applies** to a dependency that ends up in a program or a VM image, or on the published site. A tool that runs with secrets counts too, such as the one that signs releases.
- **A tool that only builds or tests** has to meet `dependencies-011`, `dependencies-014`, `dependencies-017`, and `dependencies-018`. It may miss the other rules from `dependencies-009` to `dependencies-021` without an exception, because afakt can replace it and publish the same programs.

Code that handles secrets, cryptography, or hostile input needs more: well-known users alone don't meet `dependencies-009` there. Hostile input is anything that a workload, an image, or a stranger on the network can shape.

The rules follow the life of a dependency:

- **Choose it:** `dependencies-009` to `dependencies-018` say what it has to meet.
- **Add it:** `dependencies-005` and `dependencies-019` to `dependencies-021` say what the pull request shows and where the code goes.
- **Keep it:** `dependencies-001` to `dependencies-004`, `dependencies-007`, `dependencies-008`, and `dependencies-022` to `dependencies-025` cover pins, updates, scans, and a second look.

Look at the standard library first. If it already has the hard part, it counts as the library, as with Go's `crypto/hmac`: it checks a signature, and the code around it doesn't need a dependency.

A good library for one operating system is welcome. That system's driver uses it, and the other systems use something else.

## Show the evidence

Put the evidence for each rule into the pull request, with the date when you looked. Look each version up in [OSV](https://osv.dev/). The [known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml) sets how fast to fix what a scan finds.

afakt has no program that watches a project between two updates. For `dependencies-022`, look again when Renovate proposes one.

## What counts as evidence

- **Maintainers, for `dependencies-009`:** count the people with at least 5 commits on the default branch. Leave out bots and merge commits. An organization counts only if the project's own pages say which company or foundation is behind it. A GitHub organization alone doesn't count.
- **A well-known project, for `dependencies-009` and `dependencies-012`:** link to the file where it declares the dependency, in the same major version. It has another owner, and at least 1,000 stars on GitHub. A package in Debian, Ubuntu, Fedora, or Alpine also counts.
- **A way to report a vulnerability, for `dependencies-015`:** link to a private one. That's a `SECURITY.md` of the project or its organization, GitHub's private reporting, or a security address on the project's site. A public issue tracker doesn't count.
- **The weight, for `dependencies-020`:** give the number of new packages in the lock file, and of their source lines. Tests and comments don't count. For a program, an image, or a GitHub Action, the installed size takes the place of the lines.

## Programs that read the dependencies

These read afakt's own files:

- `//ci/renovate:renovate_test` fails when a patch update no longer waits 5 days, and when a security update waits or gets another group. It also fails when the hold on `typescript` or `@storybook-astro/framework` disappears, which is a part of `dependencies-008`.
- `//ci/workflows:zizmor_test` fails on an action without a full commit hash.
- `go_mod_tidy_test` and `go_mod_scan_test` read `rules/go` alone. The first fails when `go.mod` or `go.sum` is stale. The other fails on a retracted, deprecated, or malicious module, and doesn't look for known vulnerabilities.

For `dependencies-007`, `vulnscan` looks up the packages in each `go.mod`, `pnpm-lock.yaml`, `uv.lock`, and `package-lock.json` of the repository, apart from the files in its `left-out.json`. It isn't a Bazel test yet, and doesn't run on a schedule. That's the open work of tbhb-dev/afakt#948. It can't read `images/base-alpine/apk.lock.json`. The Alpine packages there need another scan, and afakt doesn't have one yet. `govulncheck_test`, `pip_audit_test`, and `pnpm_audit_test` find known vulnerabilities too, but CI runs none of them on afakt's own lock files. `lock_cooldown_test` checks that `uv` keeps a lock file with a wait of 5 days, and it uses a sample.
