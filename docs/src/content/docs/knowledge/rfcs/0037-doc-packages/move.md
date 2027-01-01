---
type: RFC Page
title: Move and verification
description: Lists the path changes, check selection, and proposed landing order.
x-afakt-id: 01mb9gvywkf9y8h0chnsptz7gy
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 2
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T20:57:01Z"
---

# Move and verification

## Paths to update

| Area | Work in the move |
| --- | --- |
| pnpm | Replace the eight entries in `pnpm-workspace.yaml`. Regenerate the root `pnpm-lock.yaml` so the eight importer keys and the site's relative links point to `docs/packages/`. Check the moved packages' links to sibling packages and back to tokens. |
| Bazel | Move each package's `BUILD.bazel`, its `:pkg` target, and its tests. Update the five old manifest labels in `MODULE.bazel` and refresh its lockfile if needed. Check the links generated from the pnpm lock, including the links used by `docs/BUILD.bazel` and `docs/d2-images.bzl`. Preserve the renderer bundled with D2. Keep the repository file groups and Gazelle exclusions. Replace the moved packages' design-only `site_files` rules with source targets visible to the docs checks. |
| Raw values | Today `//design:raw_values_test` scans sources staged by `site_files` under `design/`, and its pre-commit hook matches only that tree. Keep that test for design and reuse the scanner from a docs test fed by the moved package sources. Give the scanner explicit scan roots and token inputs, report paths from the repository root, and move its Starlight fixtures to the new paths. Cover both test targets in the hook. |
| Layer checks and linter settings | Keep the moved source in the docs dependency-cruiser inputs and exercise the rules on package sources. Its configuration covers TypeScript and JavaScript. Use the raw-value test and Astro checks for Astro files. Run applicable Biome and TypeScript checks on the new paths. Extend the local and Bazel ignore settings for `docs/packages/*/node_modules`. |
| Pages and ownership | Update the live D2 example in `rules/README.md` and search for both old paths and labels before landing. The historical source links in this RFC describe its starting point. Apply the [ownership decision](packages.md#dependency-direction) in review. |

Sources read for this inventory include [Bazel's npm extension inputs](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/MODULE.bazel), the [design build](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/design/BUILD.bazel), the [docs build](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/docs/BUILD.bazel), and the [pre-commit configuration](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/.pre-commit-config.yaml).

## Which jobs run

Linux runs the build and test, lint, and docs jobs for both pull requests and merge groups. Since the docs job includes `//docs/...`, it picks up the relocated package tests.

For a pull request with only the proposed paths, the selector skips the binary matrix and the two image jobs. During a merge group, the changes to `MODULE.bazel` or the root pnpm lockfile select the binary matrix, the Arm VM image build, and the agent image tests. On a push to main, the lockfile change also prevents reuse of a prior platform result.

A pull request preview selects both docs and Storybook if the root pnpm lockfile or `MODULE.bazel` changes. A prose-only RFC changes the docs preview inputs and leaves the platform jobs unselected on its pull request. The macOS binary job doesn't build the docs site. Run the site build separately on the operator's Mac.

Sources read were the [CI workflow](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/.github/workflows/ci.yml), [job selector](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/ci/select/choose-jobs.sh), [result reuse script](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/ci/run/merge-queue.sh), and [preview workflow](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/.github/workflows/previews-build.yml).

## Merge order

1. Merge **docs: generate references from inline citations** first. It edits the Markdown plugin, the site manifest, and the lockfile. If the move merges first, rebase the citations patch onto the new plugin path. Check which other pull requests edit these files before starting. The open **fix(deps): update diff2html to v3.8.32** updates the shared UI manifest and lockfile. **fix(deps): update playwright monorepo to v1.66.1** updates the site manifest and lockfile. The Radix UI and TanStack dependency updates edit the shared lockfile. For those updates, regenerate the lockfile on top of whichever change merges first.
2. Move all eight directories and their wiring in one pull request. Remove the old paths in code, tests, docs, and fixtures in that change, as [changes-001](../../../../../rules/engineering/changes.yaml#changes-001) requires. Use the new paths directly. Keep feature edits and formatting out of the move so Git detects renames.
3. Check size with `bazelisk run //cmd/af -- pr size origin/main HEAD`. The [size checker](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/internal/prsize/prsize.go) uses Git rename detection and counts added lines against the old blob when it detects a rename. A pure rename adds zero. If Git misses a rename, the new file counts as an addition. The checker skips prose and exempt paths. The limits are 400 added code lines and 1,500 added raw lines. If wiring edits would put the move over either limit, merge any independent preparation first and keep the path switch atomic.
4. On Linux and the operator's Mac, check a frozen pnpm install from the root and build `//docs:dist`. Run the moved package tests, the docs tests for Markdown copies, links, diagrams, lightbox, sidebar, and theme, and both raw-value tests. Verify that the scanner catches a literal in a moved package. Check a representative rendered page and its navigation and image controls under [web-013 and web-017](../../../../../rules/engineering/web.yaml). Confirm both Linux previews. Check that the merge group selects the macOS, Linux, and Windows entries of the binary matrix.
