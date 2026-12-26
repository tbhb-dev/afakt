# Design rules

Load `elk_layout` from `@afakt_rules_design//:defs.bzl` to lay out routes with the Eclipse Layout Kernel. The line overview in `design/packages/ui/line-overview` is the only caller.

- `graph` labels a JavaScript or TypeScript module that exports `routes`. Each route has a `stops` object keyed by stop name and an `edges` array with source, destination, and label text as the first three entries of each edge.
- `options` supplies `node` dimensions (`width`, `height`), `label` measurements (`char_width`, `padding`, `height`), and a `layout` dictionary of `elk.*` options. Label width is the rounded-up product of the text length and `char_width`, plus `padding`.
- `out` is a JSON file keyed by route name. Each route contains its dimensions, stop rectangles in input order, and connectors with point strings and label centers in edge order. An unknown stop fails the build and identifies its route and edge.

The `elk_layout` rule uses the module's pinned `elkjs`. Consumers supply their graph and use the generated file as a Bazel dependency.

From the afakt root, build the line overview layout with `bazel build //design/packages/ui/line-overview:generate`. Run the consumer tests with `bazel test //:rules_smoke_design_e2e_smoke`.

## Raw values

`raw_values_test` fails on a literal value, such as a color or a size, where a design token belongs. It reads `.css` files, style props in `.tsx` files, style attributes and `css` fences in Markdown or HTML pages, Astro components, and CSS-named strings in `.mjs` modules. The scanner uses the module's pinned `postcss` and TypeScript.

- `srcs` labels the files to scan, such as a `repo_files` target. The test scans every one of these files.
- `breakpoints` labels the `values.json` file from `tokens_values`. A width in a media query must equal a token whose name starts with `breakpoint_prefix`, `layout.breakpoint.` by default. The test fails when no token does.
- `allowed_paths` lists paths, or path prefixes, from the repository root that may hold literals.
- `agent_answers` refuses every exemption, because an agent's answer can't grant itself one.

A comment on the declaration's line, or alone on the line above it, exempts it with `token-check: allow <reason>`. The output lists each exemption and ends with a count, such as `raw values: 412 files, 8 exemptions`.
