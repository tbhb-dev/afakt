# Third-party build inputs

- `rules_go_nogo.patch` backports `rules_go` commit `e5a457da`. Version 0.65.0 needs the imported package lookup to decode analyzer facts.
- `zig-downloader.cfg` tries the Bazel mirror before ziglang.org for the Linux x86-64 Zig SDK used by `hermetic_cc_toolchain` 4.3.0. macOS uses its native toolchain.

## Update Go dependencies

From the repository root, update the dependency with `go get` and run
`go mod tidy`. If the update changes `golang.org/x/tools`, update it in
`rules/go/go.mod` too and run `go mod tidy` in `rules/go`.

Run `bash third_party/vendor.sh bazelisk` from the root. The script restores
the committed `vendor/` tree so Bazel can build Gazelle even after Renovate
has run `go mod vendor`. It then runs `go mod vendor` again and generates
BUILD files with Gazelle. The script replaces local changes under `vendor/`.

The tools build tag in `analyzers.go` keeps the three `nogo` plugins in
the root module when Go tidies and vendors it. The plugins use the same
`x/tools` packages as the Bazel analyzer driver so Go sees identical types.
The script checks that the vendored version matches the rules module.

Run `bazelisk run //:gazelle_go` to update first-party BUILD files.
Review the module files and generated changes, including new files under
`vendor/`. Stage the full tree with `git add --force --all -- vendor`.
Run `bazelisk fetch //:gazelle_vendor //:nogo` to fetch the build tools,
then verify the build with
`bazelisk build --repo_env=GOPROXY=off --action_env=GOPROXY=off //...`.
