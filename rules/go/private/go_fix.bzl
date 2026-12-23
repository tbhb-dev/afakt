# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`go fix -diff` as a per-package Bazel aspect, and a test over its reports.

Each package of the module under check gets its own action that runs the
SDK's `fix` tool, the one `go fix` runs, over its sources. The action reads
the types of the package's direct dependencies from the export data rules_go
built, and their analysis facts (such as `//go:fix inline`) from an action
per dependency. Nothing compiles again, and no go command runs.
"""

load("@afakt_rules//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "shell_executable")
load("@rules_go//go:def.bzl", "GoArchive")

# The Go build configuration and standard library providers are private to rules_go.
# buildifier: disable=bzl-visibility
load("@rules_go//go/private:providers.bzl", "GoConfigInfo", "GoStdLib")
load(":golangci_lint.bzl", "GO_TOOLCHAIN", "main_repo_label", "selected")

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

GoFixInfo = provider(
    doc = "go fix facts and reports of a target and what it depends on.",
    fields = {
        "deps": "dict of package path to facts file, for the target's direct dependencies",
        "exports": "dict of package path to facts file, for the target itself",
        "reports": "depset of files: a diff per checked package, empty when clean",
    },
)

def _go_files(files):
    return [f for f in files if f.extension == "go"]

def _fix_tool(sdk):
    for f in sdk.tools.to_list():
        if f.basename in ["fix", "fix.exe"]:
            return f
    fail("the Go SDK has no fix tool")

def _analyze(ctx, name, archive, facts, check, test_files = ""):
    """Runs gofix over one archive; returns its facts file and report, if `check`."""
    sdk = ctx.toolchains[GO_TOOLCHAIN].sdk
    mode = ctx.attr._go_config[GoConfigInfo]
    stdlib = ctx.attr._go_stdlib[GoStdLib].libs
    go_mod = ctx.file._go_mod
    modules_txt = ctx.file._modules_txt if hasattr(ctx.attr, "_modules_txt") else None
    fix = _fix_tool(sdk)

    install_dir = mode.goos + "_" + mode.goarch
    if mode.race:
        install_dir += "_race"
    elif mode.msan:
        install_dir += "_msan"

    import_map = {}
    package_file = {}
    vetx = {}
    exports = []
    for dep in archive.direct:
        data = dep.data
        for path in [data.importpath] + list(data.importpath_aliases):
            import_map[path] = data.importmap
        package_file[data.importmap] = data.export_file.path
        exports.append(data.export_file)
        if data.importmap in facts:
            vetx[data.importmap] = facts[data.importmap].path

    srcs = _go_files(archive.source.srcs)
    out = ctx.actions.declare_file(name + ".vetx")
    report = ctx.actions.declare_file(name + ".diff") if check else None
    config = ctx.actions.declare_file(name + ".json")
    ctx.actions.write(config, json.encode({
        "Fix": fix.path,
        "GOARCH": mode.goarch,
        "GOOS": mode.goos,
        "GoMod": go_mod.path,
        "Goroot": sdk.root_file.dirname,
        "ImportMap": import_map,
        "ImportPath": archive.data.importpath,
        "ModulesTxt": modules_txt.path if modules_txt else "",
        "PackageFile": package_file,
        "PackagePath": archive.data.importmap,
        "Srcs": [f.path for f in srcs],
        "StdlibDir": "{}/{}".format(stdlib.to_list()[0].path, install_dir),
        "Tags": mode.tags,
        "TestFiles": test_files,
        "Vendored": not _checked(ctx, ctx.label),
        "Vetx": vetx,
        "VetxOnly": not check,
    }))
    ctx.actions.run(
        executable = ctx.executable._gofix,
        arguments = [config.path, out.path] + ([report.path] if check else []),
        inputs = depset(
            [config, go_mod, sdk.root_file] + ([modules_txt] if modules_txt else []) + srcs + exports +
            [facts[path] for path in vetx],
            # Only a check reads the standard library's sources, and staging
            # their thousands of files costs more than gathering facts.
            transitive = [stdlib] + ([sdk.srcs] if check else []),
        ),
        outputs = [out] + ([report] if check else []),
        tools = [fix],
        mnemonic = "GoFix" if check else "GoFixFacts",
        progress_message = ("Checking %{label} with go fix" if check else "Gathering go fix facts of %{label}"),
        toolchain = GO_TOOLCHAIN,
    )
    return out, report

def _checked(ctx, label):
    """Whether go fix checks the package: one of the module, not vendored."""
    go_mod = ctx.attr._go_mod.label
    if label.repo_name != go_mod.repo_name:
        return False
    if not go_mod.package:
        return not label.package.startswith("vendor/")
    return label.package == go_mod.package or label.package.startswith(go_mod.package + "/")

def _go_fix_aspect_impl(target, ctx):
    deps = {}
    reports = []
    for attr in ("deps", "embed"):
        for dep in getattr(ctx.rule.attr, attr, []) or []:
            if GoFixInfo in dep:
                deps.update(dep[GoFixInfo].exports)
                if attr == "embed":
                    deps.update(dep[GoFixInfo].deps)
                reports.append(dep[GoFixInfo].reports)

    exports = {}
    direct = []
    if GoArchive in target:
        archive = target[GoArchive]
        own = _go_files(ctx.rule.files.srcs) if hasattr(ctx.rule.files, "srcs") else []
        check = own and _checked(ctx, target.label) and "testdata" not in target.label.package.split("/")
        name = "{}.gofix-{}".format(target.label.name, ctx.attr._key)
        if ctx.rule.kind == "go_test":
            # The package with its tests, then the external test package,
            # which imports it. A go_test with `embed` alone checks its library.
            variants = [a for a in archive.direct if a.data.label == archive.data.label]
            facts = dict(deps)
            for i, variant in enumerate(sorted(variants, key = lambda a: a.data.importpath.endswith("_test"))):
                if not _go_files(variant.source.srcs):
                    continue
                test_files = "only" if variant.data.importpath.endswith("_test") else "exclude"
                out, report = _analyze(ctx, "{}.{}".format(name, i), variant, facts, True, test_files)
                facts[variant.data.importmap] = out
                direct.append(report)
        else:
            out, _ = _analyze(ctx, name, archive, deps, False)
            exports[archive.data.importmap] = out
            if check:
                direct.append(_analyze(ctx, name + ".check", archive, deps, True)[1])

    return [GoFixInfo(deps = deps, exports = exports, reports = depset(direct, transitive = reports))]

def go_fix_aspect_factory(go_mod, modules_txt = None):
    """Makes a go fix aspect for the module of `go_mod`.

    Args:
        go_mod: Label of the module's go.mod: a `Label`, or a string
            `//pkg:file` in the main repository. The aspect checks the
            packages in its directory and below, as its Go version.
        modules_txt: Label of the module's vendor/modules.txt, when it
            vendors its dependencies.

    Returns:
        An aspect.
    """
    go_mod = main_repo_label(go_mod)
    modules_txt = main_repo_label(modules_txt) if modules_txt else None
    attrs = {
        "_go_config": attr.label(default = Label("@rules_go//:go_config")),
        "_go_mod": attr.label(default = go_mod, allow_single_file = True),
        "_go_stdlib": attr.label(default = Label("@rules_go//:stdlib")),
        "_gofix": attr.label(default = Label("//private/gofix"), executable = True, cfg = "exec"),
        "_key": attr.string(default = str(hash(repr([str(go_mod), str(modules_txt)]))).replace("-", "n")),
    }
    if modules_txt:
        attrs["_modules_txt"] = attr.label(default = modules_txt, allow_single_file = True)
    return aspect(
        implementation = _go_fix_aspect_impl,
        attr_aspects = ["deps", "embed"],
        toolchains = [GO_TOOLCHAIN],
        provides = [GoFixInfo],
        attrs = attrs,
    )

def _go_fix_test_impl(ctx):
    reports = depset(transitive = [t[GoFixInfo].reports for t in ctx.attr.srcs]).to_list()
    if not reports:
        fail("srcs reach no Go source of the main repository")
    reports = [f for f in reports if selected(f, ctx.attr.packages)]

    manifest = ctx.actions.declare_file(ctx.label.name + ".reports")
    ctx.actions.write(manifest, "".join([f.short_path + "\n" for f in reports]))
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._runner,
        output = script,
        substitutions = {"@@MANIFEST@@": manifest.short_path},
        is_executable = True,
    )
    executable, runfiles = shell_executable(ctx, script, ctx.runfiles(files = [manifest] + reports))
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

def go_fix_test_factory(aspect):
    """Makes a test rule that fails when `go fix -diff` suggests a change.

    The test takes `srcs`, the Go targets to check (and through `deps` and
    `embed`, the packages of the module they reach), and `packages`, as
    golangci_lint_test does.

    Args:
        aspect: An aspect from `go_fix_aspect_factory`.

    Returns:
        A test rule.
    """
    return rule(
        implementation = _go_fix_test_impl,
        test = True,
        toolchains = SHELL_TOOLCHAINS,
        doc = "Fails when `go fix -diff` suggests a modernization of a package in `srcs` or what they depend on.",
        attrs = SHELL_ATTRS | {
            "packages": attr.string_list(
                default = ["*"],
                doc = "Bazel packages whose findings the test checks, or `*` for every one.",
            ),
            "srcs": attr.label_list(
                aspects = [aspect],
                mandatory = True,
                doc = "Go targets to check.",
            ),
            "_runner": attr.label(
                default = Label("//private:go_fix_test.sh.tpl"),
                allow_single_file = True,
            ),
        },
    )
