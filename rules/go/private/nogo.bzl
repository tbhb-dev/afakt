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
    fields = {
        "repos": "depset of the names of the repositories with a package that nogo checks",
        "results": "depset of files, each of which exists only without a finding",
    },
)

def _results_aspect_impl(target, ctx):
    # Bazel adds the files of a target's dependencies to its `_validation` group.
    # So only the action that rules_go registers for a package in nogo's scope,
    # which leaves out vendored ones, says that this target's own one is checked.
    checked = any([action.mnemonic == "ValidateNogo" for action in target.actions])
    own = getattr(target[OutputGroupInfo], "_validation", depset()) if OutputGroupInfo in target else depset()
    below = [
        dep[_NogoInfo]
        for attr in ("deps", "embed")
        for dep in getattr(ctx.rule.attr, attr, []) or []
        if _NogoInfo in dep
    ]
    return [_NogoInfo(
        repos = depset([target.label.repo_name] if checked else [], transitive = [info.repos for info in below]),
        results = depset(transitive = [own] + [info.results for info in below]),
    )]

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
    # Results from other repositories don't show that nogo still checks this one.
    repos = depset(transitive = [t[_NogoInfo].repos for t in ctx.attr.srcs])
    if ctx.label.repo_name not in repos.to_list():
        fail("nogo checks no Go package of this repository that srcs reach: " + ", ".join([str(t.label) for t in ctx.attr.srcs]))
    results = depset(transitive = [t[_NogoInfo].results for t in ctx.attr.srcs])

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
the workspace's `go_sdk.nogo` includes. It also fails to build when none of
those packages is in the test's own repository. `srcs` can be the module's
`go_targets`.""",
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
