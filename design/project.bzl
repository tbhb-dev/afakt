# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Run the tests discovered by Gazelle with their source dependency closure."""

load("@afakt_rules//repo:defs.bzl", "repo_files")
load("@afakt_rules_storybook//:defs.bzl", "storybook_test")
load("@aspect_rules_js//js:defs.bzl", "js_library", "js_test")
load("@aspect_rules_ts//ts:defs.bzl", "ts_project")

# Packages tested in Chromium before all story tests move off jsdom.
_CHROMIUM = [
    "AppShell",
    "AppShellAndNavigation",
    "ContextMenu",
    "DataTable",
    "DropdownMenu",
    "FileTree",
    "NavigationAndAudiences",
    "Select",
]

def _sources(dep):
    if dep.endswith(":styles") or dep.startswith("//design:"):
        return dep
    if ":" in dep:
        return dep + "_sources"
    return dep + ":" + dep.split("/")[-1] + "_sources"

def design_project(name, srcs, deps = [], assets = [], testonly = False, **kwargs):
    """Wrap a Gazelle ts_project and run colocated tests from source."""
    package = native.package_name()
    if not native.existing_rule("repo_files"):
        site_files()
        repo_files(exclude = ["tokens.css", "values.mjs", "values.json", "layout.json"])
    examples = package.startswith(("design/docs/", "design/storybook", "design/packages/fixtures"))
    ts_project(
        name = name,
        srcs = srcs,
        assets = assets,
        deps = deps,
        testonly = testonly or examples,
        **kwargs
    )
    js_library(
        name = name + "_sources",
        srcs = srcs + assets,
        deps = [_sources(d) for d in deps if ":node_modules/" not in d],
        testonly = testonly or examples,
    )
    if not testonly:
        return
    for kind, suffix in [("unit", ".test.tsx"), ("stories", ".stories.tsx")]:
        files = [package.removeprefix("design/") + "/" + f for f in srcs if f.endswith(suffix)]
        if files:
            js_test(
                name = name + "_" + kind,
                args = [kind] + files,
                chdir = "design",
                data = [
                    ":" + name + "_sources",
                    "//design:node_modules",
                    "//design:test_support",
                ],
                entry_point = "//design:runner",
            )
            if kind == "stories" and package.split("/")[-1] in _CHROMIUM:
                storybook_test(
                    name = name + "_chromium",
                    srcs = [
                        ":" + name + "_sources",
                        "//design:package.json",
                        "//design/storybook:storybook_sources",
                    ],
                    config_dir = "storybook",
                    framework = "react",
                    node_modules = "//design:node_modules",
                    package = "design",
                )

def site_files():
    """Stage source files in their owning package for the Storybook build."""
    js_library(
        name = "site_files",
        srcs = native.glob(
            ["**/*.tsx", "**/*.ts", "**/*.mdx", "**/*.css", "**/*.md", "**/*.html", "**/*.json", "**/*.svg", "**/*.d2", "**/*.mjs", "**/*.astro"],
            exclude = ["tokens.css", "values.mjs", "values.json", "layout.json"],
            allow_empty = True,
        ),
        deps = ["//" + native.package_name() + "/" + sub + ":site_files" for sub in native.subpackages(include = ["**"], allow_empty = True)],
        visibility = ["//design:__subpackages__"],
    )
