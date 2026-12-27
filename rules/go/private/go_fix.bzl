# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`go_fix_test`: `go fix -diff` over a module or some of its packages, offline."""

load("@afakt_rules//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "shell_executable")
load("@bazel_skylib//lib:shell.bzl", "shell")
load(":go_srcs.bzl", "GoSrcsInfo", "go_srcs_aspect")
load(":go_unit.bzl", "GO_TOOLCHAIN", "MODULE_ATTRS", "go_module_entries", "proxy_root", "scratch_tree", "sdk_files")
load(":golangci_lint.bzl", "selected")

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

def _go_fix_test_impl(ctx):
    srcs = depset(transitive = [t[GoSrcsInfo].srcs for t in ctx.attr.srcs]).to_list()
    if not srcs:
        fail("srcs reach no Go source of the main repository")
    tree = scratch_tree(ctx, [(f, rel) for _, f, rel in go_module_entries(ctx, "checked")])

    # The directories, relative to the module's, of the selected packages' files.
    prefix = ctx.file.go_mod.short_path[:-len("go.mod")]
    patterns = ["./..."]
    if "*" not in ctx.attr.packages:
        patterns = sorted({
            "./" + f.short_path[len(prefix):].rpartition("/")[0]: True
            for f in srcs
            if f.short_path.startswith(prefix) and selected(f, ctx.attr.packages)
        })
    proxy = proxy_root(ctx)
    proxy_rel = shell.quote(proxy.short_path.rpartition("/")[0]) if proxy else "''"

    sdk = ctx.toolchains[GO_TOOLCHAIN].sdk
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._runner,
        output = script,
        substitutions = {
            "@@GO@@": sdk.go.short_path,
            "@@PATTERNS@@": " ".join([shell.quote(p) for p in patterns]),
            "@@PROXY@@": proxy_rel,
            "@@SOURCES@@": shell.quote(tree.path),
        },
        is_executable = True,
    )
    if not patterns:
        runfiles = ctx.runfiles()
    else:
        runfiles = ctx.runfiles(
            files = ctx.files.proxy,
            transitive_files = sdk_files(ctx),
        ).merge(tree.runfiles)
    executable, runfiles = shell_executable(ctx, script, runfiles)
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

go_fix_test = rule(
    implementation = _go_fix_test_impl,
    test = True,
    doc = """Fails when `go fix -diff ./...` reports a suggested modernization.

The test copies the module (`go_mod`, optional `go_sum`, `data`, `siblings`,
and the main-repository Go sources `srcs` reach through `deps` and `embed`)
into a scratch tree and runs the SDK's `go fix -diff` offline, over `./...`
or over the `packages` that hold Go files.""",
    attrs = SHELL_ATTRS | MODULE_ATTRS | {
        "packages": attr.string_list(
            default = ["*"],
            doc = "Bazel packages to check, or `*` for every one.",
        ),
        "srcs": attr.label_list(
            aspects = [go_srcs_aspect],
            mandatory = True,
            doc = "go_library, go_binary and go_test targets of the module: every package to check.",
        ),
        "_runner": attr.label(
            default = Label("//private:go_fix_test.sh.tpl"),
            allow_single_file = True,
        ),
    },
    toolchains = [GO_TOOLCHAIN] + SHELL_TOOLCHAINS,
)
