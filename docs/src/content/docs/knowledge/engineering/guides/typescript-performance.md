---
type: Guide
title: How to measure TypeScript bundles
description: The byte budgets for browser and Worker bundles, and how to compare a change with them.
x-afakt-id: 01mamfr74pfecrmv9vz385bmts
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:20:40Z"
---

# How to measure TypeScript bundles

The [rules for TypeScript performance](../../../../../rules/engineering/typescript/performance.yaml) say how to set, measure, and change a budget. This page has the budgets.

## Budgets

Each limit is an initial value. A reviewed pull request can change it under [`typescript-performance-003`](../../../../../rules/engineering/typescript/performance.yaml#typescript-performance-003).

| Budget | Input | Limit | Job |
| --- | --- | --- | --- |
| Initial route assets | Unique JavaScript and CSS that the entry route loads in the production Vite build, compressed with gzip. | 200 KiB JavaScript and 50 KiB CSS, as `web-024` in the [web standard](../../../../../rules/engineering/web.yaml) states. | A Bazel test of the affected bundle, which doesn't exist yet. Until then, a reviewer reads the build output. |
| Worker script size | The bundle that `worker_bundle` produces for each environment. | The Workers platform limit for the account's plan. | `worker_deploy`, which fails an upload past the limit. |

When the bundle test exists, put its target into the verification of [`typescript-performance-004`](../../../../../rules/engineering/typescript/performance.yaml#typescript-performance-004), in place of the inspection.

## Measure a change

At the end of a production build, Vite prints each chunk with its raw size and its size after gzip. Read that list for each change to a web project, and compare it with the one from `main`. The chunk that grew shows where the new bytes come from.

Bazel hides the list if the build succeeds. These commands print the size of each script and style sheet of the docs site after gzip, in bytes, with the largest one at the end:

```sh
bazelisk build --remote_download_outputs=toplevel //docs:dist
find -L "$(bazelisk info bazel-bin)/docs/dist/_astro" -name '*.js' -o -name '*.css' | while read -r file; do
  printf '%s %s\n' "$(gzip -9 -c "$file" | wc -c)" "${file##*/}"
done | sort -n
```

Field measurements, such as how fast a page shows its main content, are for diagnosis only until enough samples come in. The [web standard](../../../../../rules/engineering/web.yaml) has their targets in `web-025`.
