# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Vale prose lint against pinned style packages, and a sync for editors."""

load("@bazel_skylib//lib:shell.bzl", "shell")
load("//runtime:defs.bzl", "python_tool")
load("//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "path_dir", "shell_executable")
load(":tree_check.bzl", "tree_check_test")

# Internal: consumers load //lint:defs.bzl.
visibility("//lint/...")

def _index(index):
    return ("00" + str(index))[-3:]

def _cache_files(packages):
    # vale names a package by its archive's file name, and later packages
    # override earlier ones, so each archive lands as NNN/<name>.zip and the
    # runner passes them to `vale sync` in that order.
    return {
        label: "vale/packages/{}/{}.zip".format(_index(index), package)
        for index, (package, label) in enumerate(packages.items())
    }

def vale_test(
        name,
        srcs,
        config = ".vale.ini",
        packages = {},
        include = ["*.md"],
        baseline = None,
        tool = Label("@afakt_rules_vale//:vale"),
        **kwargs):
    """Lints prose with Vale, offline, against pinned style packages.

    `vale sync` downloads the packages a config names; a test cannot, so the
    packages come in as pinned archives instead (`http_file` with a
    `sha256`, one per `Packages` URL in the config), and the test syncs from
    them with vale's own `vale sync`. The files to lint are picked before the sync, so the synced styles
    are never linted themselves. Keep the synced directories out of `srcs`.

    Every alert at the config's `MinAlertLevel` or above fails, a warning too.

    The shared public vocabulary is added alongside the project vocabularies
    in the scratch tree. Accepted entries also accept a possessive suffix.

    Args:
        name: Target name.
        srcs: Files to search, usually a `repo_files` target. It must include
            the project's own styles and vocabularies under StylesPath.
        config: The Vale config, such as `.vale.ini`.
        packages: Dict of package name (the archive's file name without
            `.zip`, such as `Google`) to the label of its archive, in the
            order of the config's `Packages` list.
        include: bash `[[ == ]]` patterns, matched against each file's
            tree-relative path and its basename, of the files to lint.
        baseline: Path in `srcs` of a list of files that may have alerts, as
            "COUNT PATH" lines. A listed file fails when it has more alerts than that.
        tool: The vale binary. Its basename must be `vale`.
        **kwargs: Passed to `tree_check_test`.
    """
    cache_files = dict(kwargs.pop("cache_files", {}))
    cache_files[Label("//lint/vocabulary:words.txt")] = "vale/words.txt"
    cache_files[Label("//lint/vocabulary:vale.txt")] = "vale/accept.txt"
    include_args = ["--baseline", baseline] if baseline else []
    for pattern in include:
        include_args += ["--include", pattern]
    tree_check_test(
        name = name,
        srcs = srcs,
        config = config,
        tool = Label(":vale.sh"),
        tool_args = ["{config}"] + include_args,
        path_tools = [tool],
        cache_files = cache_files | _cache_files(packages),
        **kwargs
    )

def _vale_sync_impl(ctx):
    if len(ctx.files.packages) != len(ctx.attr.package_names):
        fail("vale_sync: each package needs exactly one archive file")
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._runner,
        output = script,
        substitutions = {
            "@@CONFIG@@": shell.quote(ctx.file.config.short_path),
            "@@NAMES@@": " ".join([shell.quote(n) for n in ctx.attr.package_names]),
            "@@PACKAGES@@": " ".join([shell.quote(f.short_path) for f in ctx.files.packages]),
            "@@VALE@@": ctx.executable.tool.short_path,
        },
        is_executable = True,
    )
    runfiles = ctx.runfiles(files = [ctx.executable.tool] + ctx.files.packages)
    runfiles = runfiles.merge(ctx.attr.tool[DefaultInfo].default_runfiles)
    executable, runfiles = shell_executable(ctx, script, runfiles)
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

_vale_sync = rule(
    implementation = _vale_sync_impl,
    executable = True,
    toolchains = SHELL_TOOLCHAINS,
    doc = """`bazel run` target that writes the pinned Vale packages into the
workspace's StylesPath, the same unpacking `vale sync` does from the
config's URLs, for editors and for running vale by hand.""",
    attrs = SHELL_ATTRS | {
        "config": attr.label(
            allow_single_file = True,
            mandatory = True,
            doc = "The Vale config whose StylesPath receives the packages.",
        ),
        "package_names": attr.string_list(
            mandatory = True,
            doc = "Package names, one per archive in `packages`.",
        ),
        "packages": attr.label_list(
            allow_files = [".zip"],
            mandatory = True,
            doc = "Package archives, in the order of the config's `Packages` list.",
        ),
        "tool": attr.label(
            default = Label("@afakt_rules_vale//:vale"),
            executable = True,
            cfg = "target",
            doc = "The vale binary.",
        ),
        "_runner": attr.label(
            default = Label(":vale_sync.sh.tpl"),
            allow_single_file = True,
        ),
    },
)

def vale_sync(name, config, packages, **kwargs):
    """`bazel run` target that writes pinned Vale packages into StylesPath.

    The same unpacking `vale sync` does from the config's URLs, from the
    archives `vale_test` uses, for editors and for running vale by hand.

    Args:
        name: Target name.
        config: The Vale config whose StylesPath receives the packages.
        packages: Dict of package name to archive label, as for `vale_test`.
        **kwargs: Passed to the underlying rule (`tool`, `tags`, ...).
    """
    _vale_sync(
        name = name,
        config = config,
        package_names = packages.keys(),
        packages = packages.values(),
        **kwargs
    )

def _vale_files_impl(ctx):
    if len(ctx.files.packages) != len(ctx.attr.package_names):
        fail("vale_files: each package needs exactly one archive file")
    package_args = []
    for index, (package_name, archive) in enumerate(zip(ctx.attr.package_names, ctx.files.packages)):
        dest = "vale/packages/{}/{}.zip".format(_index(index), package_name)
        package_args += ["--package", shell.quote("{}={}".format(dest, archive.short_path))]
    baseline_args = ["--baseline", shell.quote(ctx.attr.baseline)] if ctx.attr.baseline else []
    include_args = []
    for pattern in ctx.attr.include:
        include_args += ["--include", shell.quote(pattern)]
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._runner,
        output = script,
        substitutions = {
            "@@ACCEPT@@": shell.quote(ctx.file._accept.short_path),
            "@@BASELINE_ARGS@@": " ".join(baseline_args),
            "@@CONFIG@@": shell.quote(ctx.attr.config),
            "@@GIT_DIR@@": path_dir(ctx.attr.git),
            "@@HELPER@@": ctx.executable.helper.short_path,
            "@@INCLUDE_ARGS@@": " ".join(include_args),
            "@@PACKAGE_ARGS@@": " ".join(package_args),
            "@@STYLES@@": shell.quote(ctx.attr.styles),
            "@@VALE_DIR@@": path_dir(ctx.attr.tool),
            "@@VALE_SH@@": shell.quote(ctx.file._vale_sh.short_path),
            "@@WORDS@@": shell.quote(ctx.file._words.short_path),
        },
        is_executable = True,
    )
    runfiles = ctx.runfiles(
        files = [
            ctx.executable.git,
            ctx.executable.helper,
            ctx.executable.tool,
            ctx.file._accept,
            ctx.file._vale_sh,
            ctx.file._words,
        ] + ctx.files.packages,
    )
    runfiles = runfiles.merge(ctx.attr.git[DefaultInfo].default_runfiles)
    runfiles = runfiles.merge(ctx.attr.helper[DefaultInfo].default_runfiles)
    runfiles = runfiles.merge(ctx.attr.tool[DefaultInfo].default_runfiles)
    executable, runfiles = shell_executable(ctx, script, runfiles)
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

_vale_files = rule(
    implementation = _vale_files_impl,
    executable = True,
    toolchains = SHELL_TOOLCHAINS,
    doc = """`bazel run` target that runs `vale.sh` on only the pushed or requested pages.

In a pre-push hook, prek sets `PRE_COMMIT_FROM_REF` and `PRE_COMMIT_TO_REF`.
The helper reads those pages, `config`, `styles`, and `baseline` directly
from the destination commit into a temporary tree, keeping only the baseline
lines for those pages. When `PRE_COMMIT_FROM_REF` is unset, empty, or all
zeros, all tracked files in `PRE_COMMIT_TO_REF` are checked. Without
`PRE_COMMIT_TO_REF`, file arguments are read from tracked working-tree files.

prek runs pre-push hooks for the first ref of a push only; CI's `//:vale_test`
covers the remaining refs and the full tree.""",
    attrs = SHELL_ATTRS | {
        "baseline": attr.string(
            doc = "Tree-relative path to the baseline alerts list, such as `.vale/alerts.txt`.",
        ),
        "config": attr.string(
            default = ".vale.ini",
            doc = "Tree-relative path to the Vale config.",
        ),
        "git": attr.label(
            default = "@afakt_rules_git//:git",
            executable = True,
            cfg = "target",
            allow_files = True,
            doc = "The git that reads the repository history.",
        ),
        "helper": attr.label(executable = True, cfg = "target", mandatory = True),
        "include": attr.string_list(
            default = ["*.md"],
            doc = "bash `[[ == ]]` patterns of files to lint, shared with `vale_test`.",
        ),
        "package_names": attr.string_list(
            mandatory = True,
            doc = "Package names, one per archive in `packages`.",
        ),
        "packages": attr.label_list(
            allow_files = [".zip"],
            mandatory = True,
            doc = "Package archives, in the order of the config's `Packages` list.",
        ),
        "styles": attr.string(
            default = ".vale",
            doc = "Tree-relative directory holding the project's Vale styles.",
        ),
        "tool": attr.label(
            default = Label("@afakt_rules_vale//:vale"),
            executable = True,
            cfg = "target",
            allow_files = True,
            doc = "The vale binary. Its basename must be `vale`.",
        ),
        "_accept": attr.label(
            default = Label("//lint/vocabulary:vale.txt"),
            allow_single_file = True,
        ),
        "_runner": attr.label(
            default = Label(":vale_files.sh.tpl"),
            allow_single_file = True,
        ),
        "_vale_sh": attr.label(
            default = Label(":vale.sh"),
            allow_single_file = True,
        ),
        "_words": attr.label(
            default = Label("//lint/vocabulary:words.txt"),
            allow_single_file = True,
        ),
    },
)

def vale_files(
        name,
        packages = {},
        config = ".vale.ini",
        baseline = None,
        include = ["*.md"],
        styles = ".vale",
        tool = Label("@afakt_rules_vale//:vale"),
        **kwargs):
    """`bazel run` target that lints pushed or requested pages with `vale.sh`.

    Args:
        name: Target name.
        packages: Dict of package name to archive label, as for `vale_test`.
        config: Tree-relative path to the Vale config.
        baseline: Optional tree-relative path to the baseline alerts list.
        include: bash `[[ == ]]` patterns of files to lint.
        styles: Tree-relative directory holding the project's Vale styles.
        tool: The vale binary. Its basename must be `vale`.
        **kwargs: Passed to the underlying rule.
    """
    git_read_repo = Label(":git_read.py").repo_name
    python_tool(
        name = name + ".helper",
        data = [Label(":git_read.py")],
        extra_source_roots = ["../" + git_read_repo] if git_read_repo else ["."],
        main = Label(":check_vale_files.py"),
        python_env = Label("@afakt_rules_python_runtime//:env"),
        tags = ["manual"],
        visibility = ["//visibility:private"],
    )
    _vale_files(
        name = name,
        baseline = baseline or "",
        config = config,
        helper = ":" + name + ".helper",
        include = include,
        package_names = packages.keys(),
        packages = packages.values(),
        styles = styles,
        tool = tool,
        **kwargs
    )
