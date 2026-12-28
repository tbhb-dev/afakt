# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Rules that build, test and serve a Storybook for one framework."""

load("@afakt_rules//lint:defs.bzl", "tree_check_test")
load("@aspect_rules_js//js:defs.bzl", "js_binary")
load("@aspect_rules_js//js:providers.bzl", "JsInfo")

# Internal: consumers load //:defs.bzl.
visibility("//...")

# The frameworks a Storybook can use, by the name the rules take, and the
# pinned framework package behind each.
FRAMEWORKS = {
    # A community framework, not one of Storybook's own.
    "astro": "@storybook-astro/framework",
    "html": "@storybook/html-vite",
    "react": "@storybook/react-vite",
    "web-components": "@storybook/web-components-vite",
}

# The renderer libraries each framework needs from the consumer's own
# node_modules; this module doesn't pin them.
RENDERERS = {
    "astro": ["astro"],
    "html": [],
    "react": ["react", "react-dom"],
    "web-components": ["lit"],
}

# Storybook never phones home or prompts from Bazel.
_ENV = {
    "CI": "true",
    "NO_COLOR": "1",
    "STORYBOOK_DISABLE_TELEMETRY": "1",
}

# Not yet proved on Windows: the targets are incompatible there, so `bazel
# test //...` skips them.
_NOT_WINDOWS = select({
    Label("@platforms//os:windows"): [Label("@platforms//:incompatible")],
    "//conditions:default": [],
})

def framework_error(framework):
    """Why `framework` can't be a rule's `framework`, or None when it can.

    Args:
        framework: A string.

    Returns:
        An error message, or None.
    """
    if framework in FRAMEWORKS:
        return None
    return "framework: {} isn't one of {}".format(repr(framework), ", ".join(sorted(FRAMEWORKS)))

def node_modules_error(label):
    """Why `label` can't be a rule's `node_modules`, or None when it can.

    It must be the consumer's own `npm_link_all_packages` target, in the
    main repository: the launcher finds that tree in the runfiles by its
    package path.

    Args:
        label: A Label.

    Returns:
        An error message, or None.
    """
    if label.repo_name != "":
        return "node_modules: {} is from repository @{}; pass the consumer's own npm_link_all_packages target".format(label, label.repo_name)
    if label.name.split("/")[-1] != "node_modules":
        return "node_modules: {} isn't an npm_link_all_packages target; pass the whole tree, such as //:node_modules".format(label)
    return None

def node_modules_path(label):
    """The runfiles path of a valid `node_modules` label, relative to the main repository.

    Args:
        label: A Label that node_modules_error accepts.

    Returns:
        The path, such as `node_modules` or `site/node_modules`.
    """
    return label.package + "/" + label.name if label.package else label.name

def _validated(framework, node_modules):
    error = framework_error(framework)
    if error:
        fail(error)
    label = native.package_relative_label(node_modules)
    error = node_modules_error(label)
    if error:
        fail(error)
    return node_modules_path(label)

def _launcher_env(framework, config_dir, node_modules_rel):
    return {
        "AFAKT_CONFIG_DIR": config_dir,
        "AFAKT_FRAMEWORK": framework,
        "AFAKT_FRAMEWORK_PACKAGE": FRAMEWORKS[framework],
        "AFAKT_NODE_MODULES": node_modules_rel,
        "AFAKT_RENDERERS": ",".join(RENDERERS[framework]),
    }

def _launcher(name, framework, config_dir, node_modules, node_modules_rel, testonly, env = {}, data = []):
    js_binary(
        name = name,
        data = [
            Label("//:launcher_data"),
            Label("//:node_modules"),
            node_modules,
        ] + data,
        entry_point = Label("//:launcher"),
        env = _launcher_env(framework, config_dir, node_modules_rel) | env,
        # The launcher's links point into rules_js's stores, and the
        # packages behind them must resolve their own dependencies from
        # there. rules_js's fs patch would keep the link paths instead.
        patch_node_fs = False,
        tags = ["manual"],
        testonly = testonly,
        visibility = ["//visibility:private"],
    )

def tree_path(path, package):
    """A file's path in the copy of the project, or None when it has none.

    Args:
        path: The file's short path.
        package: The package the project is in, or "" for the root.

    Returns:
        The path relative to `package`, or None for a file outside it, in
        another repository, or in a node_modules tree.
    """
    prefix = package + "/" if package else ""
    if path.startswith("../") or not path.startswith(prefix):
        return None
    path = path[len(prefix):]
    return None if "node_modules" in path.split("/") else path

def one_per_path(files, package):
    """The files of the project in `package`, one per path.

    Args:
        files: Files, several of which can have the same short path.
        package: The package the project is in, or "" for the root.

    Returns:
        A list of files. A generated file wins over a source file, so a
        stale copy in the workspace is never used.
    """
    kept = {}
    for file in files:
        if tree_path(file.short_path, package) == None:
            continue
        if file.short_path not in kept or kept[file.short_path].is_source:
            kept[file.short_path] = file
    return kept.values()

def _project_files_impl(ctx):
    files = [target[DefaultInfo].files for target in ctx.attr.srcs]
    files += [target[JsInfo].transitive_sources for target in ctx.attr.srcs if JsInfo in target]
    files = depset(transitive = files).to_list()
    return [DefaultInfo(files = depset(one_per_path(files, ctx.attr.package)))]

project_files = rule(
    implementation = _project_files_impl,
    doc = """The files of the project in `package`, as `one_per_path` picks them.

Each target gives its files and, for a JavaScript library, the sources of its
dependencies. Such a library also copies its sources to the output tree, so a
source file listed beside it has two files for one path.""",
    attrs = {
        "package": attr.string(),
        "srcs": attr.label_list(allow_files = True),
    },
)

def _project_files(name, srcs, package, testonly):
    project_files(
        name = name,
        srcs = srcs,
        package = package,
        tags = ["manual"],
        testonly = testonly,
        visibility = ["//visibility:private"],
    )
    return [":" + name]

def _storybook_build_impl(ctx):
    out = ctx.actions.declare_directory(ctx.label.name)
    manifest = ctx.actions.declare_file(ctx.label.name + ".manifest")
    ctx.actions.write(
        output = manifest,
        content = "".join(["{}\t{}\n".format(f.path, tree_path(f.short_path, ctx.attr.package)) for f in ctx.files.srcs]),
    )
    ctx.actions.run(
        executable = ctx.executable.tool,
        arguments = ["build", out.path, manifest.path],
        inputs = depset([manifest], transitive = [depset(ctx.files.srcs)]),
        outputs = [out],
        env = _ENV | {"BAZEL_BINDIR": ctx.bin_dir.path},
        mnemonic = "StorybookBuild",
        progress_message = "Building Storybook %{label}",
    )
    return [DefaultInfo(files = depset([out]))]

_storybook_build = rule(
    implementation = _storybook_build_impl,
    attrs = {
        "package": attr.string(),
        "srcs": attr.label_list(allow_files = True),
        "tool": attr.label(executable = True, cfg = "exec", mandatory = True),
    },
)

def storybook_build(name, srcs, framework, node_modules, config_dir = ".storybook", **kwargs):
    """Builds a static Storybook with `storybook build`.

    The output is a directory, named after the target, holding the built
    Storybook (`index.html`, `iframe.html` and their assets). Every path in
    it is relative, so it serves as it is from any base path, such as
    `/storybook/react/` of a GitHub Pages site. It holds no `project.json`,
    whose build time would make two builds of the same sources differ.

    The Storybook is this package's: `srcs` sit at their paths relative to
    it, and `config_dir` holds its `main` and `preview` configs. The
    `framework` attribute decides the framework; a `framework` in the main
    config keeps only its options. The a11y and Vitest addons are always
    added; the config's other add-ons come from `node_modules`, or from a
    path relative to the config directory. The renderer libraries (react and react-dom for react, lit for
    web-components, astro for astro) come from `node_modules`.

    Args:
        name: Target name, and the output directory.
        srcs: The Storybook's files: its config directory, stories and the
            sources they import, and `package.json`. A `js_library` brings
            the sources of its dependencies too. Files outside this package
            and in `node_modules` are left out.
        framework: One of `astro`, `html`, `react` or `web-components`.
        node_modules: The consumer's `npm_link_all_packages` target.
        config_dir: The config directory, relative to this package.
        **kwargs: Passed to the build rule.
    """
    rel = _validated(framework, node_modules)
    tool = name + "_launcher"
    package = native.package_name()
    testonly = kwargs.get("testonly", False)
    _launcher(tool, framework, config_dir, node_modules, rel, testonly = testonly)
    kwargs.setdefault("target_compatible_with", _NOT_WINDOWS)
    _storybook_build(
        name = name,
        srcs = _project_files(name + "_files", srcs, package, testonly),
        package = package,
        tool = ":" + tool,
        **kwargs
    )

def storybook_test(name, srcs, framework, node_modules, config_dir = ".storybook", package = None, **kwargs):
    """Runs every story as a test in the pinned Chromium.

    Vitest's browser mode renders each story, runs its play function, and
    checks the result for accessibility with axe's defaults: a violation
    fails the story. The consumer's preview can't change that: its
    `parameters.a11y` (`test`, `disable`, and axe's `config`, `options`
    and `context`) gives way to `test: "error"`, and its `a11y.manual`
    global to `false`. Only a story's or a component's own
    `parameters.a11y` or `globals.a11y` can relax the check. A run in which
    no story ran fails too.

    The project is this package's, as for storybook_build, unless `package`
    names another. A component's package can then test only its own stories,
    under the config of the Storybook above it.

    Args:
        name: Target name.
        srcs: The Storybook's files, as for storybook_build.
        framework: One of `astro`, `html`, `react` or `web-components`.
        node_modules: The consumer's `npm_link_all_packages` target.
        config_dir: The config directory, relative to `package`.
        package: The package that holds the Storybook, such as `design`; by
            default, this one.
        **kwargs: Passed to `tree_check_test`.
    """
    rel = _validated(framework, node_modules)
    if package == None:
        package = native.package_name()
    launcher = name + "_launcher"
    _launcher(
        launcher,
        framework,
        config_dir,
        node_modules,
        rel,
        testonly = True,
        env = {
            "AFAKT_PLAYWRIGHT_BROWSERS": "$(rlocationpath @afakt_rules_playwright//:chromium)",
            "AFAKT_PLAYWRIGHT_HELPER": "$(rlocationpath @afakt_rules_playwright//:browsers_path)",
        },
        data = [
            Label("@afakt_rules_playwright//:browsers_path"),
            Label("@afakt_rules_playwright//:chromium"),
        ],
    )

    # The js_binary launcher refuses to start outside its own `bazel run` or
    # test unless BAZEL_BINDIR is set; "." is its documented value for a
    # program that is not a build action.
    env = dict(_ENV)
    env.update(kwargs.pop("env", {}))
    env.setdefault("BAZEL_BINDIR", ".")
    kwargs.setdefault("target_compatible_with", _NOT_WINDOWS)
    tree_check_test(
        name = name,
        env = env,
        srcs = _project_files(name + "_files", srcs, package, testonly = True),
        strip_prefix = package,
        tool = ":" + launcher,
        tool_args = ["test"],
        output_guard = "storybook test: ran [0-9]+ stories",
        **kwargs
    )

def storybook_dev(name, framework, node_modules, config_dir = ".storybook", generated = [], **kwargs):
    """A `bazel run` target that serves this package's Storybook with `storybook dev`.

    The server runs on the consumer's own sources in the workspace
    (`BUILD_WORKSPACE_DIRECTORY`), so edits reload as they would with a
    local `storybook dev`, and serves the Storybook under a base path, such
    as `/storybook/react/`, so several can sit behind one reverse proxy at
    the paths they'd have on a site. Its generated config and Storybook's
    cache go in a temporary directory of the run's own, outside the
    workspace, so concurrent runs don't collide. It watches only that
    directory and the files the Storybook loads, not the rest of the
    system's temp directory.

    In the workspace it writes one thing: where `node_modules`' package
    declares that tree (`sb/node_modules` for `//sb:node_modules`), a
    directory linking each of the tree's packages into Bazel's output tree,
    remade each run, unless a directory or link of the consumer's own is
    there. Gitignore and bazelignore it, as for a local `pnpm install`.

    The workspace holds no file that Bazel generates, so name those the
    Storybook imports in `generated`. A relative import of one, such as
    `./tokens.css` or `./tokens.json?url`, gets the file in Bazel's output
    tree, even where the workspace has a file of the same name. Import it by
    its whole name, extension included, from JavaScript or TypeScript: a CSS
    `@import` or `url()` doesn't find it. Nothing is written into the
    workspace for this. After `bazel build` of this target, the running
    server reloads the files that changed.

    It listens on 127.0.0.1:6006 at `/` unless told otherwise, never opens
    a browser and never prompts, so it can run as a background job, and it
    stops the server and exits 0 on SIGINT or SIGTERM. Options come from
    arguments (`bazel run //sb:dev -- --port 6006 --base /storybook/react/`)
    or from the `STORYBOOK_PORT`, `STORYBOOK_HOST` and `STORYBOOK_BASE`
    environment variables; an argument wins.

    Args:
        name: Target name.
        framework: One of `astro`, `html`, `react` or `web-components`.
        node_modules: The consumer's `npm_link_all_packages` target.
        config_dir: The config directory, relative to this package.
        generated: Labels of the generated files the Storybook imports. `bazel
            run` builds them.
        **kwargs: Passed to `js_binary`.
    """
    rel = _validated(framework, node_modules)
    env = dict(_ENV)
    env.update(_launcher_env(framework, config_dir, rel))
    env.update({
        "AFAKT_GENERATED": " ".join(["$(rlocationpaths {})".format(label) for label in generated]),
        "AFAKT_PACKAGE": native.package_name(),
        "AFAKT_STORYBOOK_COMMAND": "dev",
    })
    kwargs.setdefault("target_compatible_with", _NOT_WINDOWS)
    js_binary(
        name = name,
        data = [
            Label("//:launcher_data"),
            Label("//:node_modules"),
            node_modules,
        ] + generated,
        entry_point = Label("//:launcher"),
        env = env,
        patch_node_fs = False,
        **kwargs
    )
