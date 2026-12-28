# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Component tasks and checks for saved agent answers."""

load("@afakt_rules_python//:defs.bzl", "python_tool")
load("@afakt_rules_storybook//:defs.bzl", "storybook_test")
load("@afakt_rules_typescript//:defs.bzl", "depcruise_test", "tsc_test")
load("@aspect_rules_js//js:defs.bzl", "js_test")
load("@bazel_lib//lib:copy_file.bzl", "copy_file")

def agent_use(name, page):
    """Runs a component's agent use test, or briefs and checks saved answers.

    Args:
        name: Component slug and command name.
        page: Component path under the generated documentation tree.
    """
    package = native.package_name()
    answers = "answers/" + name
    task = name + "/task.md"
    task_copy = "brief-inputs/" + task
    docs = package + "/pages/" + page

    # The executable occupies the component directory's path in runfiles.
    copy_file(name = name + "_task", src = task, out = task_copy)
    python_tool(
        name = name,
        main = "@afakt_rules//agent_use:run.py",
        args = [
            name,
            package,
            package + "/" + answers,
            package + "/instructions.md",
            package + "/" + task_copy,
            package + "/models.json",
            docs + "/index.md",
            docs + "/code/index.md",
            docs + "/accessibility/index.md",
        ],
        data = [":pages", "instructions.md", "models.json", task_copy],
        # It needs the docs site, which takes minutes to build. No test uses it,
        # so `//...` leaves it out.
        tags = ["manual"],
    )
    for answer in native.glob([answers + "/*/answer.tsx"], allow_empty = True):
        run = answer.split("/")[-2]
        prefix = name + "_" + run
        if run in ("right", "wrong") or native.existing_rule(prefix + "_types_test"):
            fail("{} is reserved as an answer name for {}".format(run, name))
        answer_checks(name = prefix, component = name, answer = answer, tags = ["manual"])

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
