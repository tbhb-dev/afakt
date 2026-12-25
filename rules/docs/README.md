# Documentation checks

Load `arc42_docs` from `@afakt_rules//docs:defs.bzl`. The macro creates a Bazel test that checks arc42 pages against [the CUE schema](schemas/docs.cue). Run `bazel test //docs:records_test` at the repository root to check the YAML files of the [afakt standards](https://github.com/tbhb-dev/afakt/blob/main/docs/src/rules/engineering/standards.yaml).
