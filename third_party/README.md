# Third-party build inputs

- `rules_go_nogo.patch` backports `rules_go` commit `e5a457da`. Version 0.65.0 needs the imported package lookup to decode analyzer facts.
- `zig-downloader.cfg` tries the Bazel mirror before ziglang.org for the Linux x86-64, Linux arm64, macOS arm64 and Windows x86-64 Zig SDKs used by `hermetic_cc_toolchain` 4.3.0. macOS builds use the native toolchain.

## Update Go dependencies

From the repository root, update the dependency with `go get` and run
`go mod tidy`. If the update changes `golang.org/x/tools`, update it in
`rules/go/go.mod` too and run `go mod tidy` in `rules/go`.

Copy the `golang.org/x/tools` version and sum from `go.sum` to the root
`MODULE.bazel`.

Run `bash third_party/vendor.sh bazelisk` from the root. The script runs
`go mod vendor` and replaces local changes under `vendor/`. It builds Gazelle
in the separate `rules/go` workspace so it can regenerate BUILD files even
after `go mod vendor` removes them. The root workspace needs those files to build
the `nogo` analyzers. The script removes upstream `AGENTS.md` and `CLAUDE.md`
files so dependency updates don't introduce instructions for this workspace.

It writes the version of containerd that `go.mod` requires to
`vendor/containerd.bzl`. All programs of containerd report that version. Gazelle
builds them with `vendored_binary` from `vendor.bzl`, for the guest only.

Builds of the daemon leave out its Kubernetes, `btrfs`, `devmapper`, and `zfs`
plugins, which the guest doesn't use. Gazelle ignores the build tags for that.
For this reason, the script excludes the plugins' files too.

`pgregory.net/rapid` is for tests only. The script marks its target `testonly`,
so Bazel refuses to build a program that depends on it.

The tools build tag in `analyzers.go` keeps the three `nogo` plugins in
the root module when Go tidies and vendors it. The plugins use the same
`x/tools` packages as the Bazel analyzer driver so Go sees identical types.
Bazel fetches that API as `@org_golang_x_tools` from the rules module.
CI runs the script to check that its version matches `vendor/modules.txt`.

Run `bazelisk run //:gazelle_go` to update first-party BUILD files.
Review the module files and generated changes, including new files under
`vendor/`. Stage the full tree with `git add --force --all -- vendor`.
Run `bazelisk fetch //...` to fetch the build tools,
then verify the build with
`bazelisk build --repo_env=GOPROXY=off --action_env=GOPROXY=off //...`.
