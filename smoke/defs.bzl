# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""One Bazel test for each rules e2e workspace."""

load("@bazel_binaries//:defs.bzl", "bazel_binaries")
load("@rules_bazel_integration_test//bazel_integration_test:defs.bzl", "bazel_integration_test")
load("@rules_smoke_workspaces//:workspaces.bzl", "WORKSPACES")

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

def rules_smoke_tests(name, runner = "//smoke:runner"):
    """Defines `rules_smoke_<workspace>` for each e2e workspace, and the `rules_smoke` suite.

    The workspaces are found by path (see extension.bzl), so a new one is
    covered without an edit here.

    Args:
        name: The name of the suite of all the tests.
        runner: The test runner, which runs the commands in a copy of the workspace.
    """
    for workspace in WORKSPACES:
        bazel_integration_test(
            name = "rules_smoke_" + workspace.name,
            test_runner = runner,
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
            timeout = "eternal",
            size = "large",
        )

    native.test_suite(
        name = name,
        tags = ["rules-smoke"],
    )
