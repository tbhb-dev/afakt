# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Unit test: the memory a lint action declares covers what golangci-lint used."""

load("@rules_testing//lib:test_suite.bzl", "test_suite")
load("@rules_testing//lib:unit_test.bzl", "unit_test")
load("//private:golangci_lint.bzl", "lint_resources", "module_lint_resources")

# Peak memory of the process tree in MB, by the number of inputs, for a small,
# a middle and the largest package of afakt.
MEASURED = {
    5961: 313,
    6055: 398,
    16804: 2440,
}

def _test_lint_resources(name):
    unit_test(name = name, impl = _test_lint_resources_impl)

def _test_lint_resources_impl(env):
    for num_inputs, used in MEASURED.items():
        declared = lint_resources("linux", num_inputs)

        # One CPU is right, so only the memory is declared.
        env.expect.that_collection(declared.keys()).contains_exactly(["memory"])
        env.expect.that_int(declared["memory"]).is_greater_than(used - 1)

    declared = module_lint_resources("linux", 22720)
    env.expect.that_int(declared["cpu"]).equals(4)
    env.expect.that_int(declared["memory"]).is_greater_than(3944)

    # Four of the largest fit beside each other in the 67 percent of 16 GB
    # that Bazel gives to actions, so a runner with four cores stays busy.
    env.expect.that_bool(4 * lint_resources("linux", 16804)["memory"] < 10700).equals(True)

def resources_test_suite(name):
    test_suite(name = name, tests = [_test_lint_resources])
