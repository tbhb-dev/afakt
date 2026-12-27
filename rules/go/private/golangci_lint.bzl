# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""golangci-lint as a per-package Bazel aspect, and a test over its reports.

Each go_library, go_binary and go_test of the main repository gets its own
action that runs the real golangci-lint binary with the consumer's config.
The action loads the package through a static GOPACKAGESDRIVER
(`//private/driver`) that answers from the metadata rules_go's
`go_pkg_info_aspect` computed: sources and export data of the package and
of every dependency, the standard library included. No go command builds
anything, and no module cache, network or Bazel server is used, so each
report is an ordinary cacheable action output.
"""

load("@afakt_rules//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "shell_executable")
load("@bazel_skylib//lib:shell.bzl", "shell")
load("@rules_go//go:def.bzl", "GoArchive")

# The Go build configuration and standard library providers are private to rules_go.
# buildifier: disable=bzl-visibility
load("@rules_go//go/private:providers.bzl", "GoConfigInfo", "GoStdLib")
load("@rules_go//go/tools/gopackagesdriver:aspect.bzl", "GoPkgInfo", "go_pkg_info_aspect")

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

GolangciLintInfo = provider(
    doc = "golangci-lint reports of a target and the main-repository targets it depends on.",
    fields = {
        "reports": """depset of files: per linted target a report `<name>.golangci-lint-<key>.txt`
(one finding per line, empty when clean) and next to it `<name>.golangci-lint-<key>.covers`
(`variant=lib` or `variant=test`, then the linted source files). `<key>` tells the
aspects made by different factory calls apart.""",
        "lints": "depset of structs, one per report, from which a test picks the ones it needs (`_picked`).",
    },
)

GO_TOOLCHAIN = "@rules_go//go:toolchain"

DEFAULT_RULE_KINDS = ["go_binary", "go_library", "go_test"]

# golangci-lint can't type-check cgo code, and on macOS a test with this tag
# reaches some. Its report is empty there, and only the other systems lint it.
_SKIP_MACOS_TAG = "no-go-lint-macos"

def _path(f):
    return f.path

def _pkg_json_line(f):
    return "pkg_json=" + f.path

def driver_config(ctx, out, pkg_info, roots, stdlib, test_main = False):
    """Writes the static driver's config file.

    Args:
        ctx: The aspect or rule context with the `_go_config` attribute
            and the Go toolchain.
        out: The file to write.
        pkg_info: GoPkgInfo of the roots, which covers their dependencies.
        roots: Package IDs (labels) to answer with.
        stdlib: The GoStdLib provider.
        test_main: Also answer with the generated main package of each root
            that is a go_test.
    """
    toolchain = ctx.toolchains[GO_TOOLCHAIN]
    mode = ctx.attr._go_config[GoConfigInfo]

    # rules_go installs instrumented archives under a suffixed directory.
    install_dir = mode.goos + "_" + mode.goarch
    if mode.race:
        install_dir += "_race"
    elif mode.msan:
        install_dir += "_msan"

    args = ctx.actions.args()
    args.set_param_file_format("multiline")
    args.add("goos=" + mode.goos)
    args.add("goarch=" + mode.goarch)
    args.add("go_version=" + toolchain.sdk.version)
    args.add("cgo_enabled=" + ("0" if mode.pure else "1"))
    args.add_all(mode.tags, format_each = "tag=%s")
    args.add_all(stdlib.libs, map_each = _path, format_each = "stdlib_pkg_dir=%s/" + install_dir, expand_directories = False)
    args.add_all(roots, format_each = "root=%s")
    if test_main:
        args.add("test_main=1")
    if pkg_info.stdlib_json_file:
        args.add("pkg_json=" + pkg_info.stdlib_json_file.path)
    args.add_all(pkg_info.pkg_json_files, map_each = _pkg_json_line)
    ctx.actions.write(out, args)

def driver_inputs(ctx, pkg_info, stdlib):
    """The files the driver and the tool read, besides the config.

    Every package's sources are inputs, the standard library's too:
    golangci-lint computes analysis facts for dependencies from source when
    its cache holds none, which in a fresh action is always.
    See golangci-lint
    pkg/goanalysis/runner_loadingpackage.go, loadingPackage.loadWithFacts
    and loadImportedPackageWithFacts. A dependency's types come from export
    data, but when loadActionCachedFacts fails (an empty cache) the action
    is marked needAnalyzeSource and the package is loaded from source;
    without sources it typechecks empty ("undefined: strings.ToUpper").
    Revisit if golangci-lint gains a facts-from-export-data mode, or if
    rules_go's nogo facts can seed its cache.

    Args:
        ctx: The aspect or rule context.
        pkg_info: GoPkgInfo of the roots.
        stdlib: The GoStdLib provider.

    Returns:
        A depset of files.
    """
    sdk = ctx.toolchains[GO_TOOLCHAIN].sdk
    return depset(
        [sdk.go, sdk.root_file] + ([pkg_info.stdlib_json_file] if pkg_info.stdlib_json_file else []),
        transitive = [
            pkg_info.pkg_json_files,
            pkg_info.compiled_go_files,
            pkg_info.export_files,
            pkg_info.stdlib_cache_dir,
            stdlib.libs,
            sdk.srcs,
            sdk.headers,
        ],
    )

def _own_go_files(ctx):
    return [f for f in ctx.rule.files.srcs if f.extension == "go"] if hasattr(ctx.rule.files, "srcs") else []

def _covered_go_files(target, ctx):
    """The workspace sources the lint action reports on.

    A go_test compiles the sources of the libraries it embeds with its own,
    as one package; golangci-lint lints that test variant in place of the
    library, so its report covers the library's files too.
    """
    files = _own_go_files(ctx)
    if ctx.rule.kind == "go_test":
        archive = target[GoArchive]
        for dep in archive.direct:
            if dep.data.label == archive.data.label:
                files = [f for f in dep.source.srcs if f.extension == "go"]
                break
    return [f for f in files if f.is_source]

def action_binary(ctx):
    """The golangci-lint file an action runs.

    On Windows the hub's executable is a Bash shim that finds the binary
    through a runfiles tree an action does not have: run the binary itself.

    Args:
        ctx: A rule or aspect context with the `_golangci_lint` attribute.

    Returns:
        The File to run.
    """
    for f in ctx.attr._golangci_lint[DefaultInfo].default_runfiles.files.to_list():
        if f.basename == "golangci-lint.exe":
            return f
    return ctx.executable._golangci_lint

def lint_resources(_os_name, num_inputs):
    """What Bazel reserves for one lint action, which starts at most so many at once.

    golangci-lint reads its dependencies from source, so its memory grows with
    the action's inputs. Measured with golangci-lint 2.16.0 on Linux over
    afakt's 241 linted targets, as the peak resident memory of the whole
    process tree: 154 to 438 MB below 6000 inputs (most are the Go SDK's),
    397 MB for the median target, and 2440 MB for 16804 inputs, the most. 0.15 MB
    for each input covers all but two of them, a package with SQLite as Go
    source and its test, which took up to 1518 MB for 6970 inputs. No action
    used more than 1.03 cores (golangci_lint.sh sets GOMAXPROCS=1), so Bazel's
    default of one CPU stands.

    Args:
        _os_name: The execution platform's OS, which Bazel passes.
        num_inputs: How many input files the action has.

    Returns:
        A dict for `resource_set`, with the memory in MB.
    """
    return {"memory": num_inputs * 15 // 100}

def _repo_relative(file):
    repo = file.owner.repo_name
    return file.short_path.removeprefix("../" + repo + "/") if repo else file.short_path

def _lint(target, ctx):
    pkg_info = target[GoPkgInfo]
    stdlib = ctx.attr._go_stdlib[GoStdLib]
    name = "{}.golangci-lint-{}".format(target.label.name, ctx.attr._key)

    config = ctx.actions.declare_file(name + ".driver")
    driver_config(ctx, config, pkg_info, [str(target[GoArchive].data.label)], stdlib)

    # Which files the report speaks for. golangci_lint_test merges reports
    # by it: findings in a file a test variant covers come from test
    # variants only, as golangci-lint itself lints a package with tests only
    # as its test variant.
    covered = _covered_go_files(target, ctx)
    covers = ctx.actions.declare_file(name + ".covers")
    test = ctx.rule.kind == "go_test"
    files = [_repo_relative(f) for f in covered]
    ctx.actions.write(covers, "".join(
        ["variant={}\n".format("test" if test else "lib")] + [f + "\n" for f in files],
    ))

    go_mod = ctx.file._go_mod if hasattr(ctx.attr, "_go_mod") else None
    mirror = ctx.actions.declare_file(name + ".mirror")
    ctx.actions.write(mirror, "".join([
        f.path + "\n"
        for f in covered + [ctx.file._config] + ([go_mod] if go_mod else []) + ctx.files._data
    ]))

    report = ctx.actions.declare_file(name + ".txt")
    mode = ctx.attr._go_config[GoConfigInfo]
    lint = struct(
        # What decides which files a build compiles, except for cgo.
        build = (mode.goos, mode.goarch, mode.race, mode.msan, tuple(mode.tags)),
        cgo = not mode.pure,
        cgo_files = None if test or _skipped(ctx) else (
            ctx.actions.declare_file(name + ".cgo.txt"),
            ctx.actions.declare_file(name + ".cgo.covers"),
        ),
        files = tuple(files),
        report = report,
        test = test,
    )
    if _skipped(ctx):
        ctx.actions.write(report, "")
        return [report, covers], [lint]
    _lint_action(target, ctx, config, mirror, report)
    if lint.cgo_files:
        ctx.actions.write(lint.cgo_files[1], "".join(["variant=cgo\n"] + [f + "\n" for f in files]))
        _lint_action(target, ctx, config, mirror, lint.cgo_files[0], lint.cgo_files[1])
    return [report, covers], [lint]

def _lint_action(target, ctx, config, mirror, report, cgo_covers = None):
    """Runs golangci-lint; with `cgo_covers`, only for files with a cgo build constraint."""
    go_mod = ctx.file._go_mod if hasattr(ctx.attr, "_go_mod") else None
    golangci_lint = action_binary(ctx)
    args = ctx.actions.args()
    args.add(golangci_lint)
    args.add(ctx.executable._report)
    args.add(ctx.executable._driver)
    args.add(config)
    args.add(ctx.toolchains[GO_TOOLCHAIN].sdk.go)
    args.add(ctx.file._config)
    args.add(go_mod.path if go_mod else "")
    args.add(mirror)
    args.add(report)
    args.add(target.label.workspace_root)
    args.add(cgo_covers or "")
    args.add_all(ctx.attr._args)

    ctx.actions.run(
        executable = ctx.executable._runner,
        arguments = [args],
        inputs = depset(
            [config, mirror, ctx.file._config] + ([go_mod] if go_mod else []) + ([cgo_covers] if cgo_covers else []) + ctx.files._data,
            transitive = [driver_inputs(ctx, target[GoPkgInfo], ctx.attr._go_stdlib[GoStdLib])],
        ),
        outputs = [report],
        tools = [golangci_lint, ctx.executable._report, ctx.executable._driver],
        mnemonic = "GolangciLint",
        progress_message = "Linting %{label} with golangci-lint",
        resource_set = lint_resources,
        toolchain = GO_TOOLCHAIN,
    )

def _skipped(ctx):
    return _SKIP_MACOS_TAG in ctx.rule.attr.tags and ctx.attr._go_config[GoConfigInfo].goos == "darwin"

def _in_module(target, ctx):
    if not hasattr(ctx.attr, "_go_mod"):
        return True
    mod_pkg = ctx.attr._go_mod.label.package
    pkg = target.label.package
    if not mod_pkg:
        return not pkg.startswith("vendor/")
    return pkg == mod_pkg or pkg.startswith(mod_pkg + "/")

def _golangci_lint_aspect_impl(target, ctx):
    transitive = []
    lints = []

    # What a skipped test reaches is in its configuration, with cgo.
    for attr in ("deps", "embed") if not _skipped(ctx) else ():
        for dep in getattr(ctx.rule.attr, attr, []) or []:
            if GolangciLintInfo in dep:
                transitive.append(dep[GolangciLintInfo].reports)
                lints.append(dep[GolangciLintInfo].lints)

    direct, lint = [], []
    if (ctx.rule.kind in ctx.attr._rule_kinds and
        target.label.repo_name in ("", ctx.attr._config.label.repo_name) and
        _in_module(target, ctx) and
        GoPkgInfo in target and
        GoArchive in target and
        _own_go_files(ctx)):
        direct, lint = _lint(target, ctx)

    reports = depset(direct, transitive = transitive)
    return [
        GolangciLintInfo(lints = depset(lint, transitive = lints), reports = reports),
        OutputGroupInfo(golangci_lint = reports),
    ]

def main_repo_label(value):
    """Resolves a label given to a factory in the main repository.

    A string label in an attribute default resolves in the repository of
    the .bzl that calls `aspect()`, which is afakt_rules_go, not the
    consumer: `"//:.golangci.yml"` would silently name this module's own
    config. So a `//` string is taken as a main-repository label; any other
    string must be passed as a `Label`.

    Args:
        value: A Label, or a string starting with `//`.

    Returns:
        A Label.
    """
    if type(value) != "string":
        return value
    if not value.startswith("//"):
        fail("{} is ambiguous here: pass Label(\"{}\") or a //-label of the main repository".format(repr(value), value))
    return Label("@@" + value)

def golangci_lint_aspect_factory(
        config,
        go_mod = None,
        tool = Label("@afakt_rules_golangci_lint//:golangci-lint"),
        data = [],
        args = [],
        rule_kinds = DEFAULT_RULE_KINDS):
    """Makes a golangci-lint aspect.

    Assign the result to a global in a .bzl file:

    ```starlark
    golangci_lint = golangci_lint_aspect_factory(config = Label("//:.golangci.yml"))
    ```

    The aspect lints each matching target of the main repository, and
    follows `deps` and `embed` to lint the main-repository targets those
    reach. On macOS it leaves out a go_test tagged `no-go-lint-macos`, which
    is for a test with `pure = "off"` that reaches cgo code. Build
    `--aspects=//tools/lint:linters.bzl%golangci_lint
    --output_groups=golangci_lint` for the reports, or wrap targets in a
    test made by `golangci_lint_test_factory`.

    Args:
        config: Label of the golangci-lint config: a `Label`, or a string
            `//pkg:file` in the main repository.
        go_mod: Label of the module's go.mod, like `config`. golangci-lint
            then runs from its directory, as it would outside Bazel, takes
            the Go version from it, and lints only targets in that module's
            package and its descendants; without it, the version is the
            SDK's and all main-repository packages are linted.
        tool: The golangci-lint binary, a label like `config`.
        data: Files the config refers to (a depguard list, a custom
            dictionary), labels like `config`.
        args: Extra `golangci-lint run` flags.
        rule_kinds: Rule kinds to lint.

    Returns:
        An aspect.
    """
    config = main_repo_label(config)
    go_mod = main_repo_label(go_mod) if go_mod else None
    tool = main_repo_label(tool)
    data = [main_repo_label(d) for d in data]

    # Two aspects can lint the same target (two configs), so each names its
    # outputs by a key derived from its settings.
    key = str(hash(repr([str(config), str(go_mod), str(tool), data, args, rule_kinds]))).replace("-", "n")
    attrs = {
        "_args": attr.string_list(default = args),
        "_config": attr.label(default = config, allow_single_file = True),
        "_data": attr.label_list(default = data, allow_files = True),
        "_driver": attr.label(
            default = Label("//private/driver"),
            executable = True,
            cfg = "exec",
        ),
        "_go_config": attr.label(default = Label("@rules_go//:go_config")),
        "_go_stdlib": attr.label(default = Label("@rules_go//:stdlib")),
        "_golangci_lint": attr.label(default = tool, executable = True, allow_files = True, cfg = "exec"),
        "_key": attr.string(default = key),
        "_report": attr.label(
            default = Label("//private/report"),
            executable = True,
            cfg = "exec",
        ),
        "_rule_kinds": attr.string_list(default = rule_kinds),
        "_runner": attr.label(
            default = Label("//private:golangci_lint_runner"),
            executable = True,
            cfg = "exec",
        ),
    }

    # An aspect's private attribute needs a default, so a missing go.mod is
    # a missing attribute.
    if go_mod:
        attrs["_go_mod"] = attr.label(default = go_mod, allow_single_file = True)
    return aspect(
        implementation = _golangci_lint_aspect_impl,
        attr_aspects = ["deps", "embed"],
        requires = [go_pkg_info_aspect],
        toolchains = [GO_TOOLCHAIN],
        provides = [GolangciLintInfo],
        attrs = attrs,
    )

def selected(f, packages):
    """Whether a test with the `packages` attribute checks the report `f`."""
    return "*" in packages or f.owner.package in packages

def _picked(lints, reports):
    """Leaves out the library reports that another report repeats.

    A test variant has all of its library's files, so golangci_lint_merge.sh
    drops the library's own findings there. And a library built with and
    without cgo has the same files twice. Each lint action costs minutes for
    a package near the top, whose dependencies golangci-lint reads from
    source each time, so one of them has to do. Files whose build constraint
    names cgo are the exception, as only one of the two builds compiles
    them: `cgo_files` holds the report on those.

    Args:
        lints: The structs from GolangciLintInfo.lints.
        reports: The reports that the test would read.

    Returns:
        The reports to read, and the `.covers` files of those from `cgo_files`.
    """
    chosen = {f: True for f in reports}
    lints = [l for l in lints if l.report in chosen]
    tested = {(l.build, l.cgo, f): True for l in lints if l.test for f in l.files}
    linted = {}
    picked, covers = [], []
    for l in [l for l in lints if l.cgo] + [l for l in lints if not l.cgo]:
        # Without cgo_files it's a test or a skipped target, and without
        # files it has only generated ones, which no report names.
        if not l.cgo_files or not l.files:
            picked.append(l.report)
            continue
        same, other = [
            (l.build, cgo, l.files) in linted or all([(l.build, cgo, f) in tested for f in l.files])
            for cgo in (l.cgo, not l.cgo)
        ]
        linted[(l.build, l.cgo, l.files)] = True
        if other and not same:
            picked.append(l.cgo_files[0])
            covers.append(l.cgo_files[1])
        elif not same:
            picked.append(l.report)
    return picked, covers

def _report_short_path(f):
    return f.short_path if f.extension == "txt" else None

def write_report_manifest(ctx, reports):
    """Writes the list of report files in `reports`, by short path.

    Args:
        ctx: The rule context.
        reports: A depset from GolangciLintInfo.reports.

    Returns:
        The manifest file.
    """
    manifest = ctx.actions.declare_file(ctx.label.name + ".reports")
    args = ctx.actions.args()
    args.set_param_file_format("multiline")
    args.add_all(reports, map_each = _report_short_path)
    ctx.actions.write(manifest, args)
    return manifest

def _golangci_lint_test_impl(ctx):
    part, parts = ctx.attr.report_part, ctx.attr.report_parts
    if part < 0 or part >= parts:
        fail("report_part is {}, and must be at least 0 and below report_parts, which is {}".format(part, parts))
    for t in ctx.attr.srcs:
        if not t[GolangciLintInfo].reports:
            fail("{} reaches no Go target of the main repository to lint".format(t.label))
    reports = depset(transitive = [t[GolangciLintInfo].reports for t in ctx.attr.srcs]).to_list()

    # Every .covers file says what was linted, but only the reports of the
    # selected packages are read, so only their lint actions run.
    covers = [f for f in reports if f.extension == "covers"]
    reports = [f for f in reports if f.extension == "txt" and selected(f, ctx.attr.packages)]
    if parts > 1:
        # Dealt by package, so that all of a package's reports are in one part.
        owners = sorted({f.owner.package: True for f in reports})
        keep = {p: True for p in owners[part::parts]}
        reports = [f for f in reports if f.owner.package in keep]
    lints = depset(transitive = [t[GolangciLintInfo].lints for t in ctx.attr.srcs]).to_list()
    reports, cgo_covers = _picked(lints, reports)
    manifest = write_report_manifest(ctx, depset(reports))
    all_covers = ctx.actions.declare_file(ctx.label.name + ".all-covers")
    ctx.actions.write(all_covers, "".join([f.short_path + "\n" for f in covers]))

    unbuilt = {f: True for f in ctx.files.expect_linted_exclude_files}
    expected = ctx.actions.declare_file(ctx.label.name + ".expected")
    ctx.actions.write(expected, "".join([
        _repo_relative(f) + "\n"
        for f in ctx.files.expect_linted
        if f.extension == "go" and f.owner.repo_name == ctx.label.repo_name and f not in unbuilt
    ]))

    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._runner,
        output = script,
        substitutions = {
            "@@COVERS@@": all_covers.short_path,
            "@@EXCLUDES@@": " ".join([shell.quote(p) for p in ctx.attr.expect_linted_exclude]),
            "@@EXPECTED@@": expected.short_path,
            "@@MANIFEST@@": manifest.short_path,
            "@@MERGE@@": ctx.executable._merge.short_path,
        },
        is_executable = True,
    )
    executable, runfiles = shell_executable(
        ctx,
        script,
        ctx.runfiles(files = [manifest, all_covers, expected, ctx.executable._merge] + covers + cgo_covers + reports),
    )
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

def golangci_lint_test_factory(aspect):
    """Makes a test rule that fails when golangci-lint reports any issue.

    ```starlark
    golangci_lint_test = golangci_lint_test_factory(golangci_lint)
    ```

    The test takes `srcs`, the Go targets to lint (and through `deps` and
    `embed`, the main-repository targets they reach). It fails when any
    report holds a finding, printing them all, and when no package was
    linted at all; a target in `srcs` that reaches nothing to lint fails
    analysis. Findings in a library's files come from a go_test that embeds
    it when `srcs` reach one, as golangci-lint lints a package with tests
    only as its test variant, and a package linted in two configurations
    (a go_binary with `pure`, `goos` or `static` transitions its deps)
    reports a finding once. Only one of the reports on a library is made,
    plus one on its files with a cgo build constraint for the other build.

    The aspect lints only what `srcs` reach, so a package nothing lists is
    silently unlinted. `expect_linted` closes that: give it the repository's
    files (a `repo_files` target), and the test fails on any `.go` file in
    it that no report covers, unless `expect_linted_exclude` matches it.

    Args:
        aspect: An aspect from `golangci_lint_aspect_factory`.

    Returns:
        A test rule.
    """
    return rule(
        implementation = _golangci_lint_test_impl,
        test = True,
        toolchains = SHELL_TOOLCHAINS,
        doc = "Fails when golangci-lint reports an issue in `srcs` or the main-repository targets they depend on.",
        attrs = SHELL_ATTRS | {
            "expect_linted": attr.label_list(
                allow_files = True,
                doc = "Files whose `.go` files must all be linted, usually a `repo_files` target.",
            ),
            "expect_linted_exclude_files": attr.label_list(
                allow_files = True,
                doc = "Files in `expect_linted` that need not be linted here, such as the sources that only another platform builds.",
            ),
            "expect_linted_exclude": attr.string_list(
                doc = "Bash glob patterns of `.go` files in `expect_linted` that need not be linted (fixtures, testdata). `*` also matches `/`.",
            ),
            "packages": attr.string_list(
                default = ["*"],
                doc = "Bazel packages whose findings the test checks, or `*` for every one. Every file in `expect_linted` must be linted either way.",
            ),
            "report_part": attr.int(
                doc = "Which of the `report_parts` this test reads, from 0.",
            ),
            "report_parts": attr.int(
                default = 1,
                doc = "Into how many parts the selected packages are shared, so that as many tests can check them on as many machines. Each part checks `expect_linted` for every file.",
            ),
            "srcs": attr.label_list(
                aspects = [aspect],
                mandatory = True,
                doc = "Go targets to lint.",
            ),
            "_merge": attr.label(
                default = Label("//private:golangci_lint_merge.sh"),
                allow_single_file = True,
                executable = True,
                cfg = "target",
            ),
            "_runner": attr.label(
                default = Label("//private:golangci_lint_test.sh.tpl"),
                allow_single_file = True,
            ),
        },
    )
