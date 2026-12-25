# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""One Storybook fixture: its build, tests and dev server."""

load("@afakt_rules_storybook//:defs.bzl", "storybook_build", "storybook_dev", "storybook_test")
load("@aspect_rules_js//js:defs.bzl", "js_test")

NOT_WINDOWS = select({
    "@platforms//os:windows": ["@platforms//:incompatible"],
    "//conditions:default": [],
})

def storybook_fixture(framework, heading, refusals = False, node_modules = "//:node_modules", empty_tree = False, stories = [], brand = "", generated = [], addons = False):
    """This package's Storybook for `framework`, built, tested and served.

    Args:
        framework: The framework the rules take.
        heading: The heading the Greeting story renders.
        refusals: Whether the dev test also proves the dev server's refusals.
        node_modules: The npm_link_all_packages target the renderer comes from.
        empty_tree: Whether that target links no package.
        stories: Targets of subpackages with more stories to build and test.
        brand: The title the manager config gives the sidebar, if there is one.
        generated: Targets whose files the stories import.
        addons: Whether the config adds addon-docs, for an MDX page, and the
            add-on in .storybook/addon, both of which the dev test asks for.
    """
    srcs = native.glob([".storybook/**", "src/**", "package.json"])

    storybook_build(
        name = "dist",
        srcs = srcs + stories + generated,
        framework = framework,
        node_modules = node_modules,
    )

    js_test(
        name = "dist_paths_test",
        args = ["$(rootpath :dist)"],
        data = [":dist", "//:dist_paths_test"],
        entry_point = "//:dist_paths_test",
        target_compatible_with = NOT_WINDOWS,
    )

    # The built Storybook served from the base path a Pages site gives it.
    js_test(
        name = "dist_test",
        args = [
            "$(rootpath :dist)",
            "/storybook/{}/".format(framework),
            "greeting--static",
            "'{}'".format(heading),
            "'{}'".format(brand),
        ],
        data = [
            ":dist",
            "//:dist_test",
            "//:node_modules/playwright-core",
            "@afakt_rules_playwright//:browsers_path",
            "@afakt_rules_playwright//:chromium",
        ],
        entry_point = "//:dist_test",
        env = {
            "AFAKT_PLAYWRIGHT_BROWSERS": "$(rlocationpath @afakt_rules_playwright//:chromium)",
            "AFAKT_PLAYWRIGHT_HELPER": "$(rlocationpath @afakt_rules_playwright//:browsers_path)",
        },
        patch_node_fs = False,
        # It launches Chromium, whose libraries agent hosts lack.
        tags = ["ci-only"],
        target_compatible_with = NOT_WINDOWS,
    )

    storybook_test(
        name = "storybook_test",
        srcs = srcs + stories + generated,
        framework = framework,
        node_modules = node_modules,
    )

    storybook_dev(
        name = "dev",
        framework = framework,
        generated = generated,
        node_modules = node_modules,
    )

    # The dev server, run as `bazel run` would run it, over a copy of the
    # Storybook in a workspace, under the base path the reverse proxy gives it.
    files = ["//{}:{}".format(native.package_name(), f) for f in srcs]
    js_test(
        name = "dev_test",
        args = (["--refusals"] if refusals else []) + [
            "$(rootpath :dev)",
            "$(rootpath :dist_launcher)",
            "/storybook/{}/".format(framework),
        ] + ["$(rootpath {})".format(f) for f in files],
        data = [
            ":dev",
            ":dist_launcher",
            "//:dev_test",
        ] + files + generated,
        entry_point = "//:dev_test",
        env = {
            "AFAKT_SMOKE_ADDONS": "1" if addons else "0",
            "AFAKT_SMOKE_EMPTY_TREE": "1" if empty_tree else "0",
            "AFAKT_SMOKE_GENERATED": " ".join(["$(rlocationpaths {})".format(label) for label in generated]),
            "AFAKT_SMOKE_NODE_MODULES": "/".join([p for p in [node_modules[2:].split(":")[0] if node_modules.startswith("//") else native.package_name(), "node_modules"] if p]),
        },
        target_compatible_with = NOT_WINDOWS,
    )
