# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""A test that runs golangci-lint once over all of a module's Go targets.

An aspect collects the go_library, go_binary and go_test targets that `srcs`
reach. For each build of them (a system, an architecture, with or without
cgo), one action runs the real golangci-lint binary with the consumer's
config. It loads the packages through a static GOPACKAGESDRIVER
(`//private/driver`) that answers from the metadata rules_go's
`go_pkg_info_aspect` computed: sources and export data of the packages and
of every dependency, the standard library included. No go command builds
anything, and no module cache, network or Bazel server is used, so each
report is an ordinary cacheable action output.

One action for each package would read the dependencies from source again for
every one of them, which is most of the work.
"""

load("@afakt_rules//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "shell_executable")
load("@bazel_skylib//lib:shell.bzl", "shell")
load("@rules_go//go:def.bzl", "GoArchive")

# The Go build configuration and standard library providers are private to rules_go.
# buildifier: disable=bzl-visibility
load("@rules_go//go/private:providers.bzl", "GoConfigInfo", "GoStdLib")
load("@rules_go//go/tools/gopackagesdriver:aspect.bzl", "GoPkgInfo", "go_pkg_info_aspect")
load(":platform.bzl", "platform_transition")

# Internal: consumers load //:defs.bzl.
visibility(["//", "//private/...", "//tests/..."])

_LintInfo = provider(
    doc = "The Go targets that a target reaches, itself included.",
    fields = {"lints": "depset of structs, one for each target (`_lint`)"},
)

GO_TOOLCHAIN = "@rules_go//go:toolchain"

_RULE_KINDS = ["go_binary", "go_library", "go_test"]

# golangci-lint can't type-check cgo code, and on macOS a test with this tag
# reaches some. Only the other systems lint it.
_SKIP_MACOS_TAG = "no-go-lint-macos"

def _path(f):
    return f.path

def _pkg_json_line(f):
    return "pkg_json=" + f.path

def driver_config(ctx, out, pkg_info, roots, stdlib, mode, test_main = False):
    """Writes the static driver's config file.

    Args:
        ctx: The rule context with the Go toolchain.
        out: The file to write.
        pkg_info: GoPkgInfo of the roots, which covers their dependencies.
        roots: Package IDs (labels) to answer with. golangci_lint.sh adds its own.
        stdlib: The GoStdLib provider.
        mode: The GoConfigInfo of the roots' build.
        test_main: Also answer with the generated main package of each root
            that is a go_test.
    """
    toolchain = ctx.toolchains[GO_TOOLCHAIN]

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

def merge_pkg_info(infos):
    """Merges the GoPkgInfo of many targets of the same build, for driver_config and driver_inputs."""
    stdlib_json = [i.stdlib_json_file for i in infos if i.stdlib_json_file]
    return struct(
        stdlib_json_file = stdlib_json[0] if stdlib_json else None,
        stdlib_cache_dir = depset(transitive = [i.stdlib_cache_dir for i in infos if i.stdlib_cache_dir]),
        pkg_json_files = depset(transitive = [i.pkg_json_files for i in infos]),
        compiled_go_files = depset(transitive = [i.compiled_go_files for i in infos]),
        export_files = depset(transitive = [i.export_files for i in infos]),
    )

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
        ctx: The rule context.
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

# With more targets than this, a run gets four threads.
_FEW_TARGETS = 8

def lint_resources(_os_name, num_inputs):
    """What Bazel reserves for a run over a few targets, which starts at most so many at once.

    golangci-lint reads its dependencies from source, so its memory grows with
    the action's inputs. Measured with golangci-lint 2.16.0 on Linux over
    afakt's 241 targets, one in each run, as the peak resident memory of the whole
    process tree: 154 to 438 MB below 6000 inputs (most are the Go SDK's),
    397 MB for the median target, and 2440 MB for 16804 inputs, the most. 0.15 MB
    for each input covers all but two of them, a package with SQLite as Go
    source and its test, which took up to 1518 MB for 6970 inputs. No action
    used more than 1.03 cores with one thread, so Bazel's default of one CPU
    stands.

    Args:
        _os_name: The execution platform's OS, which Bazel passes.
        num_inputs: How many input files the action has.

    Returns:
        A dict for `resource_set`, with the memory in MB.
    """
    return {"memory": num_inputs * 15 // 100}

# Measured as above: 3944 MB over 350 targets of afakt with 22720 inputs, 3264 MB
# over 162 targets with 20247 inputs, and 671 MB over 10 targets with 8355 inputs.
def module_lint_resources(_os_name, num_inputs):
    """What Bazel reserves for a run over many targets, which has four threads."""
    return {"cpu": 4, "memory": num_inputs // 5}

def _repo_relative(file):
    repo = file.owner.repo_name
    return file.short_path.removeprefix("../" + repo + "/") if repo else file.short_path

def _lint_aspect_impl(target, ctx):
    mode = ctx.attr._go_config[GoConfigInfo]

    # golangci-lint can't read this test there, so what it reaches doesn't count either.
    skipped = _SKIP_MACOS_TAG in ctx.rule.attr.tags and mode.goos == "darwin"
    transitive = [
        dep[_LintInfo].lints
        for attr in ("deps", "embed")
        for dep in getattr(ctx.rule.attr, attr, []) or []
        if _LintInfo in dep and not skipped
    ]
    direct = []
    if ctx.rule.kind in _RULE_KINDS and GoPkgInfo in target and GoArchive in target and _own_go_files(ctx):
        sources = tuple(_covered_go_files(target, ctx))
        direct.append(struct(
            # What decides which files a build compiles, except for cgo.
            build = (target.label.workspace_root, mode.goos, mode.goarch, mode.race, mode.msan, tuple(mode.tags)),
            cgo = not mode.pure,
            files = tuple([_repo_relative(f) for f in sources]),
            id = str(target[GoArchive].data.label),
            label = target.label,
            mode = mode,
            pkg_info = target[GoPkgInfo],
            skipped = skipped,
            sources = sources,
            stdlib = ctx.attr._go_stdlib[GoStdLib],
            test = ctx.rule.kind == "go_test",
        ))
    return [_LintInfo(lints = depset(direct, transitive = transitive))]

_lint_aspect = aspect(
    implementation = _lint_aspect_impl,
    attr_aspects = ["deps", "embed"],
    requires = [go_pkg_info_aspect],
    provides = [_LintInfo],
    attrs = {
        "_go_config": attr.label(default = Label("@rules_go//:go_config")),
        "_go_stdlib": attr.label(default = Label("@rules_go//:stdlib")),
    },
)

def main_repo_label(value):
    """Resolves a label given to a factory in the main repository.

    A string label in an attribute default resolves in the repository of
    the .bzl that calls `rule()`, which is afakt_rules_go, not the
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

def _in_module(label, config, go_mod):
    if label.repo_name not in ("", config.repo_name):
        return False
    if not go_mod:
        return True
    if not go_mod.package:
        return not label.package.startswith("vendor/")
    return label.package == go_mod.package or label.package.startswith(go_mod.package + "/")

def _runs(lints, linted_build):
    """Shares the targets among the runs, one for each build, so that no file gets checked twice.

    golangci-lint itself checks a package with tests only together with them:
    a function that only tests use isn't unused. So a test takes its library's
    files, also from another build. And a library that is built with and
    without cgo has the same files twice, so its second build checks only the
    files that the first one leaves out: those targets are in `rest`, the others
    in `whole`. Go knows which files those are, and golangci_lint.sh asks it.

    With `linted_build`, another test lints that build. Then every target is in
    `rest`, for the files that this build leaves out. A library whose files a
    test of its own build has is left out.
    """
    tested = {(l.build, l.cgo, f): True for l in lints if l.test for f in l.files}
    tested_anywhere = {f: True for l in lints if l.test for f in l.files}
    linted, runs = {}, {}
    for l in [l for l in lints if l.cgo] + [l for l in lints if not l.cgo]:
        if l.skipped:
            continue
        run = runs.setdefault((l.build, l.cgo), struct(whole = [], rest = []))
        if linted_build:
            if l.test or not all([(l.build, l.cgo, f) in tested for f in l.files]):
                run.rest.append(l)
            continue

        # A target without files has only generated ones, which no finding names.
        if l.test or not l.files:
            run.whole.append(l)
            continue
        same, other = [
            (l.build, cgo, l.files) in linted or all([(l.build, cgo, f) in tested for f in l.files])
            for cgo in (l.cgo, not l.cgo)
        ]
        linted[(l.build, l.cgo, l.files)] = True
        if other and not same:
            run.rest.append(l)
        elif not same and not all([f in tested_anywhere for f in l.files]):
            run.whole.append(l)
    return [run for run in runs.values() if run.whole or run.rest]

def _lint(ctx, name, run, many):
    """Runs golangci-lint for one of `_runs`, with four threads if the module has `many` targets."""
    lints = run.whole + run.rest
    first = lints[0]
    pkg_info = merge_pkg_info([l.pkg_info for l in lints])
    config = ctx.actions.declare_file(name + ".driver")
    driver_config(ctx, config, pkg_info, [], first.stdlib, first.mode)

    roots = ctx.actions.declare_file(name + ".roots")
    ctx.actions.write(roots, "".join(
        [l.id + "\n" for l in run.whole] +
        ["{}\t{}\n".format(l.id, f) for l in run.rest for f in l.files],
    ))

    files = [ctx.file._config] + ctx.files._go_mod + ctx.files._data
    mirror = ctx.actions.declare_file(name + ".mirror")
    paths = {f.path: True for l in lints for f in l.sources} | {f.path: True for f in files}
    ctx.actions.write(mirror, "".join([path + "\n" for path in paths]))

    golangci_lint = action_binary(ctx)
    report = ctx.actions.declare_file(name + ".txt")
    args = ctx.actions.args()
    args.add(golangci_lint)
    args.add(ctx.executable._report)
    args.add(ctx.executable._driver)
    args.add(config)
    args.add(ctx.toolchains[GO_TOOLCHAIN].sdk.go)
    args.add(ctx.file._config)
    args.add(ctx.files._go_mod[0].path if ctx.files._go_mod else "")
    args.add(mirror)
    args.add(report)
    args.add(first.label.workspace_root)
    args.add(roots)
    args.add(4 if many else 1)

    # Without `linted_build`, the other build of this one's system has the rest.
    args.add(ctx.attr.linted_build or "{}/{}/{}".format(first.mode.goos, first.mode.goarch, 1 if first.mode.pure else 0))

    ctx.actions.run(
        executable = ctx.executable._runner,
        arguments = [args],
        inputs = depset(
            [config, mirror, roots] + files,
            transitive = [driver_inputs(ctx, pkg_info, first.stdlib)],
        ),
        outputs = [report],
        tools = [golangci_lint, ctx.executable._report, ctx.executable._driver],
        mnemonic = "GolangciLint",
        progress_message = "Linting %{{label}} for {}/{} with golangci-lint".format(first.mode.goos, first.mode.goarch),
        resource_set = module_lint_resources if many else lint_resources,
        toolchain = GO_TOOLCHAIN,
    )
    return report

def _golangci_lint_test_impl(ctx):
    go_mod = ctx.attr._go_mod[0].label if ctx.attr._go_mod else None
    lints = {}
    for t in ctx.attr.srcs:
        reached = [l for l in t[_LintInfo].lints.to_list() if _in_module(l.label, ctx.attr._config.label, go_mod)]
        if not reached:
            fail("{} reaches no Go target of the main repository to lint".format(t.label))
        lints.update({(l.build, l.cgo, l.id): l for l in reached})
    lints = lints.values()

    # Choose first: a library whose test isn't chosen gets checked alone.
    selected = [l for l in lints if "*" in ctx.attr.packages or l.label.package in ctx.attr.packages]
    runs = _runs(selected, ctx.attr.linted_build)
    reports = [_lint(ctx, "{}.{}".format(ctx.label.name, i), run, len(lints) > _FEW_TARGETS) for i, run in enumerate(runs)]

    unbuilt = {f: True for f in ctx.files.expect_linted_exclude_files}
    expected = ctx.actions.declare_file(ctx.label.name + ".expected")
    ctx.actions.write(expected, "".join([
        _repo_relative(f) + "\n"
        for f in ctx.files.expect_linted
        if f.extension == "go" and f.owner.repo_name == ctx.label.repo_name and f not in unbuilt
    ]))
    covered = ctx.actions.declare_file(ctx.label.name + ".covered")
    ctx.actions.write(covered, "".join([f + "\n" for f in {f: True for l in lints for f in l.files}]))

    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.expand_template(
        template = ctx.file._test_runner,
        output = script,
        substitutions = {
            "@@COUNT@@": str(len({l.id: True for run in runs for l in run.whole + run.rest})),
            "@@COVERED@@": covered.short_path,
            "@@EXCLUDES@@": " ".join([shell.quote(p) for p in ctx.attr.expect_linted_exclude]),
            "@@EXPECTED@@": expected.short_path,
            "@@REPORTS@@": " ".join([shell.quote(f.short_path) for f in reports]),
        },
        is_executable = True,
    )
    executable, runfiles = shell_executable(ctx, script, ctx.runfiles(files = [covered, expected] + reports))
    return [
        DefaultInfo(executable = executable, runfiles = runfiles),
        OutputGroupInfo(golangci_lint = depset(reports)),
    ]

def golangci_lint_test_factory(
        config,
        go_mod = None,
        tool = Label("@afakt_rules_golangci_lint//:golangci-lint"),
        data = []):
    """Makes a test rule that fails when golangci-lint reports any issue.

    ```starlark
    golangci_lint_test = golangci_lint_test_factory(config = Label("//:.golangci.yml"))
    ```

    The test takes `srcs`, the Go targets to lint, and lints the
    main-repository targets that they reach through `deps` and `embed`, too.
    It fails when a report holds a finding, printing them all, and a target
    in `srcs` that reaches nothing to lint fails analysis. Findings in a
    library's files come from a go_test that embeds it when `srcs` reach one,
    as golangci-lint lints a package with tests only as its test variant. On
    macOS it leaves out a go_test tagged `no-go-lint-macos`, which is for a
    test with `pure = "off"` that reaches cgo code.

    The test lints only what `srcs` reach, so a package nothing lists is
    silently unlinted. `expect_linted` closes that: give it the repository's
    files (a `repo_files` target), and the test fails on any `.go` file in
    it that no run covers, unless `expect_linted_exclude` matches it.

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

    Returns:
        A test rule.
    """
    return rule(
        implementation = _golangci_lint_test_impl,
        test = True,
        toolchains = [GO_TOOLCHAIN] + SHELL_TOOLCHAINS,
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
            "linted_build": attr.string(
                doc = "A build that another test lints, as `GOOS/GOARCH/CGO`, such as `linux/amd64/1`. Only findings count in files that this build leaves out.",
            ),
            "packages": attr.string_list(
                default = ["*"],
                doc = "Bazel packages whose findings the test checks, or `*` for every one. Every file in `expect_linted` must be linted either way.",
            ),
            "platform": attr.label(
                doc = "The platform to lint `srcs` for, such as `@rules_go//go/toolchain:linux_arm64`; without it, the test's own.",
            ),
            "srcs": attr.label_list(
                aspects = [_lint_aspect],
                cfg = platform_transition,
                mandatory = True,
                doc = "Go targets to lint.",
            ),
            "_config": attr.label(default = main_repo_label(config), allow_single_file = True),
            "_data": attr.label_list(default = [main_repo_label(d) for d in data], allow_files = True),
            "_driver": attr.label(
                default = Label("//private/driver"),
                executable = True,
                cfg = "exec",
            ),
            # A list, because a private attribute with one label needs a default.
            "_go_mod": attr.label_list(default = [main_repo_label(go_mod)] if go_mod else [], allow_files = True),
            "_golangci_lint": attr.label(default = main_repo_label(tool), executable = True, allow_files = True, cfg = "exec"),
            "_report": attr.label(
                default = Label("//private/report"),
                executable = True,
                cfg = "exec",
            ),
            "_runner": attr.label(
                default = Label("//private:golangci_lint_runner"),
                executable = True,
                cfg = "exec",
            ),
            "_test_runner": attr.label(
                default = Label("//private:golangci_lint_test.sh.tpl"),
                allow_single_file = True,
            ),
        },
    )
