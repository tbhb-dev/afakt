# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`go_nogo_test`: the workspace's nogo over Go targets, built for a system of choice.

A build runs nogo on each package for one system, so it never sees the files of
the others. This test needs nogo's results for its platform and nothing more:
Bazel compiles the packages there, but links and runs nothing.
"""

load("@afakt_rules//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "shell_executable")

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

_NogoInfo = provider(
    doc = "The nogo results that a target reaches.",
    fields = {"results": "depset of files, each of which exists only without a finding"},
)

def _results_aspect_impl(target, ctx):
    # A package outside nogo's scope, such as a vendored one, has none.
    own = getattr(target[OutputGroupInfo], "_validation", depset()) if OutputGroupInfo in target else depset()
    return [_NogoInfo(results = depset(transitive = [own] + [
        dep[_NogoInfo].results
        for attr in ("deps", "embed")
        for dep in getattr(ctx.rule.attr, attr, []) or []
        if _NogoInfo in dep
    ]))]

_results_aspect = aspect(
    implementation = _results_aspect_impl,
    attr_aspects = ["deps", "embed"],
)

_platform = transition(
    implementation = lambda _settings, attr: {"//command_line_option:platforms": str(attr.platform)},
    inputs = [],
    outputs = ["//command_line_option:platforms"],
)

def _go_nogo_test_impl(ctx):
    results = depset(transitive = [t[_NogoInfo].results for t in ctx.attr.srcs])
    if not results:
        fail("srcs reach no Go package that nogo checks")

    # Bazel builds the results before it runs this, and a finding fails that.
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.write(script, "#!/usr/bin/env bash\necho 'ok: no findings'\n", is_executable = True)
    executable, runfiles = shell_executable(ctx, script, ctx.runfiles(transitive_files = results))
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

go_nogo_test = rule(
    implementation = _go_nogo_test_impl,
    test = True,
    doc = """Fails to build when nogo finds something in the Go packages for `platform`.

It checks each package that `srcs` reach through `deps` and `embed`, and that
the workspace's `go_sdk.nogo` includes. `srcs` can be the module's `go_targets`.""",
    attrs = SHELL_ATTRS | {
        "platform": attr.label(
            mandatory = True,
            doc = "The platform to build for, such as `@rules_go//go/toolchain:windows_amd64`.",
        ),
        "srcs": attr.label_list(
            aspects = [_results_aspect],
            cfg = _platform,
            mandatory = True,
            doc = "Go targets, or targets whose `deps` are Go targets.",
        ),
    },
    toolchains = SHELL_TOOLCHAINS,
)
