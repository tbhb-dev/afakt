# Design rules

Load `elk_layout` from `@afakt_rules_design//:defs.bzl` to lay out routes with the Eclipse Layout Kernel. The line overview in `design/packages/ui/line-overview` is the only caller.

- `graph` labels a JavaScript or TypeScript module that exports `routes`. Each route has a `stops` object keyed by stop name and an `edges` array with source, destination, and label text as the first three entries of each edge.
- `options` supplies `node` dimensions (`width`, `height`), `label` measurements (`char_width`, `padding`, `height`), and a `layout` dictionary of `elk.*` options. Label width is the rounded-up product of the text length and `char_width`, plus `padding`.
- `out` is a JSON file keyed by route name. Each route contains its dimensions, stop rectangles in input order, and connectors with point strings and label centers in edge order. An unknown stop fails the build and identifies its route and edge.

The rule uses the module's pinned `elkjs`. Consumers supply their graph and use the generated file as a Bazel dependency.

From the afakt root, build the line overview layout with `bazel build //design/packages/ui/line-overview:generate`. Run the consumer tests with `bazel test //:rules_smoke_design_e2e_smoke`.

Load `design_docs_test` from `@afakt_rules_design//:defs.bzl` to check the design system's component and pattern documentation pages with Node's test runner over a copy of `srcs`. This rule knows the page layout of this design system and has one caller (`//design:docs_test`).

- `srcs` must include both the `design` tree and the `pages` tree.
- `design` defaults to `"design"`.
- `pages` defaults to `"docs/src/content/docs/knowledge/design"`.
- Other keyword arguments pass through to `tree_check_test`.

From the afakt root, run the check with `bazel test //design:docs_test`.
