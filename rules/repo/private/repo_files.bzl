# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Implementation of `repo_files`."""

load(":go_targets.bzl", "go_targets")

# Internal: consumers load //repo:defs.bzl.
visibility("//repo/...")

def repo_files(name = "repo_files", exclude = [], exclude_subpackages = [], go_exclude_subpackages = [], visibility = None, **kwargs):
    """Every file in this package and, recursively, in its subpackages.

    `glob()` stops at package boundaries, so a whole-tree check that globs
    from the root never sees a file that lives in a subpackage. This macro
    collects the package's own files plus the same-named target of each
    direct subpackage, so calling it in every BUILD file chains the whole
    tree together. The chain fails closed: a subpackage that does not call
    the macro has no such target, and analysis of the parent fails.

    It also declares `go_targets` in the same way: a `testonly`, `manual`
    target whose `deps` are the package's Go rules and the `go_targets` of its
    direct subpackages. Give it to `golangci_lint_test` or
    `go_arch_lint_test`, and a new Go package needs no entry anywhere. It
    lists each go_test, each go_library that no listed rule embeds, and each
    go_binary that has its own sources or the tag `go-lint`, which lints it
    under its own `goos` or `pure`. A rule restricted to
    `@platforms//os:linux`, `@platforms//os:macos` or `@platforms//os:windows`
    is a dependency on that system only, and the output group `linux_only`,
    `macos_only` or `windows_only` holds the sources of such rules on every
    platform. A rule tagged `no-go-lint` stays out, whatever its restriction,
    and its sources are in the output group `unlinted`. No other restriction is
    supported. The output group `go_srcs` holds the Go files that any of these
    rules lists, the restricted and the tagged ones included, on every platform.
    Generated files aren't in it.

    A third chain, `go_files`, has what Go and Gazelle read: every `.go` file,
    also those that no rule lists, `go.mod`, `go.sum`, and `MODULE.bazel` with
    the files that it includes. Unlike `go_targets`, it has no other
    dependency, so a test that reads only these doesn't run for a change to a
    page or a workflow.

    Directories that hold no source (VCS metadata, virtualenvs, caches) are
    best kept out of every package with `ignore_directories` in REPO.bazel;
    `exclude` takes the remaining per-package file patterns.

    Args:
        name: Target name. Every package in the chain must use the same one.
        exclude: Glob patterns to leave out of this package's files.
        exclude_subpackages: Patterns of subpackages to leave out of the
            chain. Needed for directories in `.bazelignore` that hold BUILD
            files, such as nested modules: `subpackages()` lists them
            anyway, and loading one fails as a deleted package.
        go_exclude_subpackages: Patterns of subpackages that `go_targets`
            leaves out as well.
        visibility: Defaults to public, so a parent package can depend on it.
        **kwargs: Passed to the underlying `filegroup`.
    """
    package = native.package_name()

    # Bazel's convenience symlinks (.bazel-bin, .bazel-<repo>, ... under
    # --symlink_prefix=.bazel-) sit at the root. Unless REPO.bazel ignores
    # them, glob() follows them into the output tree, and `subpackages()`
    # lists them even when it does; loading one fails as a deleted package.
    #
    # Obsidian writes its vault settings to `.obsidian` when the repository
    # is opened as a vault; they are never source files.
    #
    # In a linked worktree or a submodule, `.git` is a file, which
    # REPO.bazel's ignore_directories can't name, and copied into a check's
    # tree it would pose as a repository. It is never a source file.
    skip = ([".bazel-*", "bazel-*"] if not package else []) + exclude_subpackages
    exclude = exclude + [".bazel-*/**", "bazel-*/**", ".git", ".obsidian/**"] if not package else exclude
    children = [
        "//" + (package + "/" + sub if package else sub)
        for sub in native.subpackages(include = ["**"], exclude = skip, allow_empty = True)
    ]
    go_targets(
        name = "go_targets",
        subpackages = [
            "//{}:go_targets".format(package + "/" + sub if package else sub)
            for sub in native.subpackages(include = ["**"], exclude = skip + go_exclude_subpackages, allow_empty = True)
        ],
        visibility = ["//visibility:public"],
    )
    native.filegroup(
        name = name,
        srcs = native.glob(["**"], exclude = exclude, allow_empty = True) + [c + ":" + name for c in children],
        visibility = visibility or ["//visibility:public"],
        **kwargs
    )
    native.filegroup(
        name = "go_files",
        srcs = native.glob(
            [
                "**/*.go",
                "**/*MODULE.bazel",
                "**/go.mod",
                "**/go.sum",
            ],
            exclude = exclude,
            allow_empty = True,
        ) + [c + ":go_files" for c in children],
        visibility = ["//visibility:public"],
    )
