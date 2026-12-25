# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""One Bazel test for each rules e2e workspace."""

visibility("public")

# Run in each workspace, in order. A query loads the module graph, so a
# MODULE.bazel that names a module no override provides fails there, before any
# test runs. `//...` skips manual targets, so a workspace whose proofs are
# manual names them too.
_DEFAULT_COMMANDS = ["query //...", "test //..."]
_EXTRA_COMMANDS = {
    # The govulncheck proofs name a vulnerable x/text and need the Go proxy.
    "rules/go/e2e/smoke": ["test //:govulncheck_proofs"],
}
_TIMEOUTS = {
    # Cold runs without disk or remote cache take more than `long` (300s):
    # 557s on origin/main (f1d15148e, load avg 79-127 on 24 CPUs) and 338s with
    # this change (cf053cebb, load avg 62), both with identical 896 actions
    # and 30 GolangciLint actions. CI took 225.8s cached on main, 300.0s flaky
    # on #1567, and timed out twice at 300s on #1586.
    "rules/go/e2e/smoke": "eternal",
}

def rules_smoke_tests(name, workspaces, bazel_binaries, bazel_integration_test):
    """Defines `rules_smoke_<workspace>` for each e2e workspace, and the `rules_smoke` suite.

    The workspaces are found by path (see extension.bzl), so a new one is
    covered without an edit here.

    Args:
        name: The name of the suite of all the tests.
        workspaces: Consumer workspaces discovered by the extension.
        bazel_binaries: Bazel versions registered by the root.
        bazel_integration_test: Integration test macro from the root module.
    """
    for workspace in workspaces:
        bazel_integration_test(
            name = "rules_smoke_" + workspace.name,
            test_runner = Label("//smoke:runner"),
            bazel_version = bazel_binaries.versions.current,
            bazel_binaries = bazel_binaries,
            workspace_path = workspace.path,
            workspace_files = [workspace.files],
            env = {
                "RULES_SMOKE_COMMANDS": "\n".join(_DEFAULT_COMMANDS + _EXTRA_COMMANDS.get(workspace.path, [])),
                "RULES_SMOKE_WORKSPACE": workspace.path,
            },
            # The workspace fetches its modules from the network.
            tags = ["rules-smoke", "requires-network", "cpu:2"],
            timeout = _TIMEOUTS.get(workspace.path, "long"),
            size = "large",
        )

    native.test_suite(
        name = name,
        tags = ["rules-smoke"],
    )
