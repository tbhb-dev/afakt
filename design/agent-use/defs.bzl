# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The checks of one agent's answer to a component's task."""

load("@afakt_rules_storybook//:defs.bzl", "storybook_test")
load("@afakt_rules_typescript//:defs.bzl", "depcruise_test", "tsc_test")
load("@aspect_rules_js//js:defs.bzl", "js_test")
load("@bazel_lib//lib:copy_file.bzl", "copy_file")

def answer_checks(name, component, answer, tags = []):
    """Checks an answer's types, imports, styles, and behavior.

    Args:
        name: Prefix of the tests: `<name>_types_test`, `<name>_imports_test`,
            `<name>_raw_values_test`, and `<name>_use_test`.
        component: The folder with the task's `checks.stories.tsx`.
        answer: The `.tsx` file that the agent wrote.
        tags: Tags for each test.
    """
    folder = "checks/" + name
    answer_copy = folder + "/answer.tsx"
    stories_copy = folder + "/checks.stories.tsx"
    copy_file(
        name = name + "_answer",
        src = answer,
        out = answer_copy,
    )
    copy_file(
        name = name + "_stories",
        src = component + "/checks.stories.tsx",
        out = stories_copy,
    )
    tsc_test(
        name = name + "_types_test",
        srcs = [
            answer_copy,
            "package.json",
            "tsconfig.json",
            ":ui_types",
        ],
        config = "design/agent-use/tsconfig.json",
        node_modules = [":node_modules"],
        tags = tags,
    )
    depcruise_test(
        name = name + "_imports_test",
        srcs = [
            answer_copy,
            ".dependency-cruiser.cjs",
            "package.json",
        ],
        config = "design/agent-use/.dependency-cruiser.cjs",
        dirs = ["design/agent-use/checks"],
        node_modules = [":node_modules"],
        tags = tags,
    )
    js_test(
        name = name + "_raw_values_test",
        args = ["agent-use/" + folder],
        chdir = "design",
        data = [
            answer_copy,
            "//design:node_modules",
            "//design:raw_values_fixtures",
            "//design/packages/tokens:values.json",
        ],
        entry_point = "//design:raw_values_check",
        tags = tags,
    )
    storybook_test(
        name = name + "_use_test",
        srcs = [
            answer_copy,
            stories_copy,
            "package.json",
        ] + native.glob([".storybook/**"]),
        framework = "react",
        node_modules = ":node_modules",
        tags = tags,
    )
