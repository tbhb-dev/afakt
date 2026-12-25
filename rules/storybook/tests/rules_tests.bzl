# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Unit tests for the validation the rules run when loaded.

The rules are macros, so their fail() runs in the loading phase, where an
analysis test can't catch it. The checks are functions, tested here; the
macros fail with exactly the messages they return.
"""

load("@rules_testing//lib:test_suite.bzl", "test_suite")
load("//private:storybook.bzl", "FRAMEWORKS", "RENDERERS", "framework_error", "node_modules_error", "node_modules_path", "one_per_path", "tree_path")

def _test_frameworks(env):
    for framework in ["astro", "html", "react", "web-components"]:
        env.expect.that_bool(framework_error(framework) == None).equals(True)
    env.expect.that_collection(FRAMEWORKS.keys()).contains_exactly(RENDERERS.keys())

def _test_bad_framework(env):
    env.expect.that_str(framework_error("vue")).equals(
        "framework: \"vue\" isn't one of astro, html, react, web-components",
    )

def _test_main_repo_tree(env):
    env.expect.that_bool(node_modules_error(Label("@@//:node_modules")) == None).equals(True)
    env.expect.that_str(node_modules_path(Label("@@//:node_modules"))).equals("node_modules")
    env.expect.that_str(node_modules_path(Label("@@//sb:node_modules"))).equals("sb/node_modules")

def _test_other_repo(env):
    error = node_modules_error(Label("@@other+//:node_modules"))
    env.expect.that_str(error).equals(
        "node_modules: @@other+//:node_modules is from repository @other+; pass the consumer's own npm_link_all_packages target",
    )

def _test_not_a_tree(env):
    error = node_modules_error(Label("@@//:node_modules/react"))
    env.expect.that_str(error).contains("isn't an npm_link_all_packages target")

def _test_tree_path(env):
    for path, package, want in [
        ("sb/src/a.ts", "sb", "src/a.ts"),
        ("src/a.ts", "", "src/a.ts"),
        ("other/a.ts", "sb", None),
        ("sbx/a.ts", "sb", None),
        ("../other+/a.ts", "", None),
        ("sb/node_modules/react/index.js", "sb", None),
        ("sb/src/node_modules.ts", "sb", "src/node_modules.ts"),
    ]:
        env.expect.that_bool(tree_path(path, package) == want).equals(True)

def _test_one_per_path(env):
    def file(short_path, is_source):
        return struct(short_path = short_path, is_source = is_source)

    source = file("sb/a.ts", True)
    generated = file("sb/a.ts", False)
    other = file("sb/b.ts", True)
    outside = file("other/c.ts", True)
    for files in [
        [source, generated, other, outside],
        [generated, outside, source, other],
    ]:
        env.expect.that_collection(one_per_path(files, "sb")).contains_exactly([generated, other])

def rules_test_suite(name):
    test_suite(
        name = name,
        basic_tests = [
            _test_bad_framework,
            _test_frameworks,
            _test_main_repo_tree,
            _test_not_a_tree,
            _test_one_per_path,
            _test_other_repo,
            _test_tree_path,
        ],
    )
