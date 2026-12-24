# Documentation checks

Load `standards_docs` or `arc42_docs` from `@afakt_rules//docs:defs.bzl`. Both macros create Bazel tests that check Markdown against [the CUE schema](schemas/docs.cue). Run `bazel test //docs:records_test` at the repository root to check the YAML files of the [afakt standards](https://github.com/tbhb-dev/afakt/blob/main/docs/src/rules/engineering/standards.yaml).
