# Documentation checks

Load `standards_docs` or `arc42_docs` from `@afakt_rules//docs:defs.bzl`. Both macros create Bazel tests that check Markdown against [the CUE schema](schemas/docs.cue). Run `bazel test //docs/src/content/docs/knowledge/engineering/rules:standards_docs_test //docs/src/content/docs/knowledge/design/rules:standards_docs_test` at the repository root to check [afakt standards](https://github.com/tbhb-dev/afakt/blob/main/docs/src/content/docs/knowledge/engineering/rules/standards.md).
