# Third-party build inputs

- `rules_go_nogo.patch` backports `rules_go` commit `e5a457da`. Version 0.65.0 needs the imported package lookup to decode analyzer facts.
- `zig-downloader.cfg` tries the Bazel mirror before ziglang.org for the Linux x86-64 Zig SDK used by `hermetic_cc_toolchain` 4.3.0. macOS uses its native toolchain.
