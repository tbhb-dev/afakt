# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Build the packages that Gazelle finds, and keep their sources for the npm packages."""

load("@afakt_rules//repo:defs.bzl", "repo_files")
load("@aspect_rules_js//js:defs.bzl", "js_library")
load("@aspect_rules_ts//ts:defs.bzl", "ts_project")

def _sources(dep):
    if dep.endswith(":styles") or dep.startswith("//design:"):
        return dep
    if ":" in dep:
        return dep + "_sources"
    return dep + ":" + dep.split("/")[-1] + "_sources"

def design_project(name, srcs, deps = [], assets = [], testonly = False, **kwargs):
    """Wrap a Gazelle ts_project, with a library of its sources and those of its dependencies."""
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
    if not (testonly or examples):
        js_library(
            name = name + "_sources",
            srcs = srcs + assets,
            deps = [_sources(d) for d in deps if ":node_modules/" not in d],
        )

def site_files():
    """Stage source files in their owning package for the Storybook build."""
    js_library(
        name = "site_files",
        srcs = native.glob(
            ["**/*.tsx", "**/*.ts", "**/*.mdx", "**/*.css", "**/*.md", "**/*.html", "**/*.json", "**/*.svg", "**/*.d2", "**/*.mjs", "**/*.astro"],
            exclude = ["testdata/**", "tokens.css", "values.mjs", "values.json", "layout.json"],
            allow_empty = True,
        ),
        deps = ["//" + native.package_name() + "/" + sub + ":site_files" for sub in native.subpackages(include = ["**"], allow_empty = True)],
        visibility = ["//design:__subpackages__"],
    )
