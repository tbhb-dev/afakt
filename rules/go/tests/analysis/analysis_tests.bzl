# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Analysis tests: the targets that golangci_lint_test lints, and the rules' validation."""

load("@afakt_rules//quality:defs.bzl", "mutation_os_constraints")
load("@rules_go//go:def.bzl", "go_binary", "go_library", "go_test")
load("@rules_testing//lib:analysis_test.bzl", "analysis_test", "test_suite")
load("@rules_testing//lib:truth.bzl", "matching")
load("@rules_testing//lib:unit_test.bzl", "unit_test")
load("@rules_testing//lib:util.bzl", "TestingAspectInfo", "util")
load("//:defs.bzl", "go_arch_lint_test", "go_deadcode_test", "go_mod_scan_test", "go_mod_tidy_test", "go_nogo_test", "gomutants_test")
load("//private:golangci_lint.bzl", "main_repo_label")
load("//private:gomutants.bzl", "default_flags")
load("//tests/golangci:linters.bzl", "fixture_lint_test", "outside_lint_test")
load("//tests/siblings:linters.bzl", "app_lint_test")

FIXTURE = "//tests/golangci/fixture"

def _written(target, extension):
    """The lines of the files with this extension that the target writes."""
    return [
        line
        for action in target[TestingAspectInfo].actions
        for f in action.outputs.to_list()
        if f.extension == extension
        for line in action.content.splitlines()
    ]

# Expects these targets in golangci-lint's runs, by name. With ` rest`, only the
# files of a target count that another build leaves out: the one with the other
# cgo setting, or `linted_build`.
def _lints_test(name, srcs, lints, lint_test = fixture_lint_test, packages = ["*"], linted_build = "", **kwargs):
    util.helper_target(lint_test, name = name + "_subject", srcs = srcs, linted_build = linted_build, packages = packages, testonly = True)

    def impl(env, target):
        roots = {}
        for line in _written(target, "roots"):
            root, _, file = line.partition("\t")
            roots[root.rpartition(":")[2] + (" rest" if file else "")] = True
        env.expect.that_collection(roots.keys()).contains_exactly(lints)

    analysis_test(name = name, impl = impl, target = name + "_subject", **kwargs)

def _test_library(name):
    _lints_test(name, [FIXTURE + "/clean"], ["clean"])

def _test_library_linted_once(name):
    # A library with a test, in builds with and without cgo, gets checked whole once.
    _lints_test(name, [FIXTURE + "/builds:builds_test", FIXTURE + "/builds/pure"], ["builds rest", "builds_test", "pure"])

def _test_untested_library_linted_once(name):
    # Without a test, one of the two builds checks it whole. The library has no cgo
    # setting of its own, and `.bazelrc` turns cgo off for tests on a Mac.
    with_cgo = {str(Label("@rules_go//go/config:pure")): False}
    _lints_test(name, [FIXTURE + "/builds", FIXTURE + "/builds/pure"], ["builds", "builds rest", "pure"], config_settings = with_cgo)

def _test_linted_build_leaves_out_files_only(name):
    # Another test lints the build, so no target is checked whole, and one that
    # has only generated files isn't checked at all. The library without cgo
    # has no test of its own build.
    util.helper_target(native.genrule, name = name + "_go", outs = [name + ".go"], cmd = "echo package generated > $@")
    util.helper_target(go_library, name = name + "_generated", srcs = [name + ".go"], importpath = "example.com/generated")
    srcs = [FIXTURE + "/builds:builds_test", FIXTURE + "/builds/pure", ":" + name + "_generated"]
    _lints_test(name, srcs, ["builds rest", "builds_test rest", "pure rest"], outside_lint_test, linted_build = "linux/amd64/1")

def _test_linted_build_skips_tested_library(name):
    # The test has the files of its library, from the same build.
    _lints_test(name, [FIXTURE + "/builds:builds_test"], ["builds_test rest"], linted_build = "linux/amd64/1")

def _test_library_tested_in_another_build(name):
    # The test takes its library's files, also from another system's build.
    util.helper_target(
        go_binary,
        name = name + "_windows",
        embed = [FIXTURE + "/a"],
        goarch = "arm64",
        goos = "windows",
        pure = "on",
        tags = ["manual"],
    )
    _lints_test(name, [FIXTURE + "/a:a_test", ":" + name + "_windows"], ["a_test"])

def _test_library_chosen_without_its_test(name):
    util.helper_target(go_test, name = name + "_test", srcs = ["//tests/gomod/tidy:main.go"], embed = [FIXTURE + "/a"])
    _lints_test(name, [":" + name + "_test"], ["a"], outside_lint_test, [Label(FIXTURE + "/a").package])

def _test_follows_deps_and_embed(name):
    _lints_test(name, [FIXTURE + "/b:b_test"], ["a", "b_test"])

def _test_binary_without_sources(name):
    # A binary that only embeds a library has nothing of its own to lint.
    util.helper_target(
        go_binary,
        name = name + "_binary",
        embed = [FIXTURE + "/clean"],
        tags = ["manual"],
    )
    _lints_test(name, [":" + name + "_binary"], ["clean"])

_DepsInfo = provider(doc = "The names of a target's `deps`.", fields = ["names"])

def _deps_aspect_impl(_target, ctx):
    return [_DepsInfo(names = [dep.label.name for dep in ctx.rule.attr.deps])]

_deps_aspect = aspect(implementation = _deps_aspect_impl)

def _deps_impl(ctx):
    target = ctx.attr.targets[0]
    return [target[_DepsInfo], target[OutputGroupInfo]]

_deps_of = rule(
    implementation = _deps_impl,
    attrs = {"targets": attr.label_list(aspects = [_deps_aspect])},
)

def _on(platform):
    return {
        "//command_line_option:platforms": [str(Label("@rules_go//go/toolchain:" + platform))],
        str(Label("@rules_go//go/config:pure")): True,
    }

def _go_targets_test(name, platform, names):
    util.helper_target(_deps_of, name = name + "_subject", targets = [FIXTURE + "/targets:go_targets"], testonly = True)

    def impl(env, target):
        env.expect.that_collection(target[_DepsInfo].names).contains_exactly(names)
        env.expect.that_collection(
            [f.basename for f in target[OutputGroupInfo].linux_only.to_list()],
        ).contains_exactly(["targets.go"])
        env.expect.that_collection(
            [f.basename for f in target[OutputGroupInfo].macos_only.to_list()],
        ).contains_exactly(["targets.go"])
        env.expect.that_collection(
            [f.basename for f in target[OutputGroupInfo].windows_only.to_list()],
        ).contains_exactly(["windows.go"])
        env.expect.that_collection(
            [f.basename for f in target[OutputGroupInfo].unlinted.to_list()],
        ).contains_exactly(["skipped.go"])

        # Every platform knows the files of every rule, and those of the child package.
        env.expect.that_collection(
            [f.basename for f in target[OutputGroupInfo].go_srcs.to_list()],
        ).contains_exactly(["child.go", "skipped.go", "targets.go", "windows.go"])

    analysis_test(
        name = name,
        impl = impl,
        target = name + "_subject",
        config_settings = _on(platform),
    )

# `built` is reached through its binary and `tested` through its test.
def _test_go_targets_linux(name):
    _go_targets_test(name, "linux_amd64", ["built_binary", "go_targets", "linux_test", "portable", "portable_test", "run", "tested_test"])

# The rules for other systems drop out, but their sources stay known.
def _test_go_targets_darwin(name):
    _go_targets_test(name, "darwin_arm64", ["built_binary", "go_targets", "macos_test", "portable", "run", "tested_test"])

def _test_skip_macos_linux(name):
    _lints_test(name, [FIXTURE + "/b:b_cgo_test"], ["a", "b_cgo_test"], config_settings = _on("linux_amd64"))

def _test_skip_macos_darwin(name):
    _lints_test(name, [FIXTURE + "/b:b_cgo_test"], [], config_settings = _on("darwin_arm64"))

def _test_skip_macos_covers(name):
    """Another system lints the files of a skipped test, so nobody misses them."""
    util.helper_target(fixture_lint_test, name = name + "_subject", srcs = [FIXTURE + "/b:b_cgo_test"], testonly = True)

    def impl(env, target):
        env.expect.that_collection(_written(target, "covered")).contains("tests/golangci/fixture/b/b_test.go")

    analysis_test(name = name, impl = impl, target = name + "_subject", config_settings = _on("darwin_arm64"))

def _test_scopes_to_go_mod(name):
    _lints_test(name, ["//tests/siblings/app/label:label_test"], ["label_test"], lint_test = app_lint_test)

def _expect_failure(text):
    def impl(env, target):
        env.expect.that_target(target).failures().contains_predicate(matching.str_matches("*{}*".format(text)))

    return impl

def _test_deadcode_without_go_targets(name):
    util.helper_target(
        go_deadcode_test,
        name = name + "_subject",
        srcs = [FIXTURE + ":repo_files"],
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("srcs reach no Go package of the main repository"),
        target = name + "_subject",
        expect_failure = True,
    )

def _checked_impl(ctx):
    windows = ctx.target_platform_has_constraint(ctx.attr._windows[platform_common.ConstraintValueInfo])
    out = ctx.actions.declare_file(ctx.label.name + (".windows" if windows else ".other"))
    ctx.actions.write(out, "", mnemonic = "ValidateNogo")
    return [OutputGroupInfo(_validation = [out])]

# Stands in for a Go rule in nogo's scope, which leaves out this module's tests.
checked = rule(
    implementation = _checked_impl,
    attrs = {
        "deps": attr.label_list(),
        "embed": attr.label_list(),
        "_windows": attr.label(default = "@platforms//os:windows"),
    },
)

# Stands in for `go_targets`, which has no result of its own.
_gathers = rule(implementation = lambda _ctx: [], attrs = {"deps": attr.label_list()})

def _test_nogo_follows_deps_and_embed(name):
    """The test needs each result it reaches, from the build for its platform."""
    util.helper_target(checked, name = name + "_dep")
    util.helper_target(checked, name = name + "_embedded")
    util.helper_target(checked, name = name + "_root", embed = [name + "_embedded"], deps = [name + "_dep"])
    util.helper_target(_gathers, name = name + "_all", deps = [name + "_root"])
    util.helper_target(
        go_nogo_test,
        name = name + "_subject",
        srcs = [name + "_all"],
        platform = "@rules_go//go/toolchain:windows_amd64",
        tags = ["manual"],
    )

    def impl(env, target):
        files = [f.basename for f in target[DefaultInfo].default_runfiles.files.to_list()]
        env.expect.that_collection(files).contains_at_least([name + part + ".windows" for part in ("_dep", "_embedded", "_root")])

    analysis_test(name = name, impl = impl, target = name + "_subject")

def _test_nogo_checks_nothing(name):
    util.helper_target(
        go_nogo_test,
        name = name + "_subject",
        srcs = [FIXTURE + ":repo_files"],
        platform = "@rules_go//go/toolchain:windows_amd64",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("nogo checks no Go package of this repository that srcs reach: *//tests/golangci/fixture:repo_files"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_nogo_checks_only_another_repository(name):
    # Bazel adds the other repository's result to the `_validation` group of `_all`.
    util.helper_target(_gathers, name = name + "_all", deps = [Label("@nogo_other_repo//:checked")])
    util.helper_target(
        go_nogo_test,
        name = name + "_subject",
        srcs = [name + "_all"],
        platform = "@rules_go//go/toolchain:windows_amd64",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("nogo checks no Go package of this repository that srcs reach: *//tests/analysis:{}_all".format(name)),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_lint_src_reaching_nothing(name):
    util.helper_target(
        fixture_lint_test,
        name = name + "_subject",
        srcs = [FIXTURE + "/clean", FIXTURE + ":repo_files"],
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("//tests/golangci/fixture:repo_files reaches no Go target of the main repository to lint"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_arch_lint_without_go_sources(name):
    util.helper_target(
        go_arch_lint_test,
        name = name + "_subject",
        srcs = [FIXTURE + ":repo_files"],
        config = FIXTURE + ":.golangci.yml",
        go_mod = FIXTURE + ":go.mod",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("srcs reach no Go source of the main repository"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_arch_lint_source_outside_siblings(name):
    # A sibling is let in by its go.mod; any other directory is still outside.
    util.helper_target(
        go_arch_lint_test,
        name = name + "_subject",
        srcs = [FIXTURE + "/a"],
        config = "//tests/siblings/app:.go-arch-lint.yml",
        go_mod = "//tests/siblings/app:go.mod",
        siblings = ["//tests/siblings/lib:go.mod"],
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("tests/golangci/fixture/a/a.go is not in the module directory *tests/siblings/app/"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_tidy_source_outside_module(name):
    util.helper_target(
        go_mod_tidy_test,
        name = name + "_subject",
        srcs = ["//tests/gomod/untidy:main.go"],
        go_mod = "//tests/gomod/tidy:go.mod",
        go_sum = "//tests/gomod/tidy:go.sum",
        proxy = "@gomod_fixture_proxy//:proxy",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("tests/gomod/untidy/main.go is not in the module directory *tests/gomod/tidy/"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_tidy_proxy_not_a_proxy(name):
    util.helper_target(
        go_mod_tidy_test,
        name = name + "_subject",
        srcs = ["//tests/gomod/tidy:main.go"],
        go_mod = "//tests/gomod/tidy:go.mod",
        go_sum = "//tests/gomod/tidy:go.sum",
        proxy = "//tests/gomod/tidy:go.sum",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("proxy must be a go_mod_proxy repository's :proxy target"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_scan_tags(name):
    # scan_test is a real (not manual) target: the rule must tag it so.
    analysis_test(name = name, impl = _expect_scan_tags, target = "//tests/gomod:scan_test")

def _expect_scan_tags(env, target):
    tags = env.expect.that_target(target).tags()
    tags.contains_at_least(["requires-network", "external"])
    tags.contains_none_of(["manual"])

def _test_scan_source_outside_module(name):
    util.helper_target(
        go_mod_scan_test,
        name = name + "_subject",
        srcs = ["//tests/gomod/untidy:main.go"],
        go_mod = "//tests/gomod/tidy:go.mod",
        go_sum = "//tests/gomod/tidy:go.sum",
        proxy = "@gomod_fixture_proxy//:proxy",
    )
    analysis_test(
        name = name,
        impl = _expect_failure("tests/gomod/untidy/main.go is not in the module directory *tests/gomod/tidy/"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_main_repo_label(name):
    unit_test(name = name, impl = _test_main_repo_label_impl)

def _test_main_repo_label_impl(env):
    # A //-string is the main repository's, whichever .bzl resolves it.
    env.expect.that_str(str(main_repo_label("//:.golangci.yml"))).equals("@@//:.golangci.yml")
    env.expect.that_str(str(main_repo_label("//pkg:go.mod"))).equals("@@//pkg:go.mod")
    label = Label("//tests/golangci/fixture:go.mod")
    env.expect.that_bool(main_repo_label(label) == label).equals(True)

def _test_gomutants_flags_by_exec_os(name):
    unit_test(name = name, impl = _test_gomutants_flags_by_exec_os_impl)

def _test_gomutants_flags_by_exec_os_impl(env):
    # The flags follow the execution platform's OS, which the Go SDK reports.
    env.expect.that_collection(default_flags("windows")).contains("--timeout-coefficient=40")
    env.expect.that_collection(default_flags("windows")).contains("--timeout-min=60s")
    for goos in ["linux", "darwin", ""]:
        env.expect.that_collection(default_flags(goos)).contains_exactly(["--timeout-min=20s", "--test-flags=-failfast"]).in_order()

def _test_gomutants_target_compatible_with(name):
    cases = []
    for suffix, kwargs in [
        ("unspecified", {}),
        ("empty", {"target_compatible_with": []}),
        ("incompatible", {"target_compatible_with": [Label("@platforms//:incompatible")]}),
    ]:
        subject = name + "_" + suffix
        util.helper_target(
            gomutants_test,
            name = subject,
            tests = [FIXTURE + "/a:a_test", FIXTURE + "/b:b_test"],
            go_mod = FIXTURE + ":go.mod",
            **kwargs
        )
        for target in [subject, subject + ".tests_golangci_fixture_a", subject + ".tests_golangci_fixture_b"]:
            constraints = native.existing_rule(target).get("target_compatible_with", [])
            cases.append((
                [native.package_relative_label(constraint) for constraint in constraints],
                kwargs.get("target_compatible_with", []),
            ))

    def impl(env):
        for actual, expected in cases:
            env.expect.that_collection(actual).contains_exactly(expected)

    unit_test(name = name, impl = impl)

def _test_gomutants_forwards_gate_attrs(name):
    cases = []
    for suffix, kwargs in [
        ("default", {}),
        ("advisory", {"advisory": True}),
        ("full_scope", {"require_scope": "full"}),
        ("both", {"advisory": True, "require_scope": "full"}),
    ]:
        subject = name + "_" + suffix
        util.helper_target(
            gomutants_test,
            name = subject,
            tests = [FIXTURE + "/a:a_test", FIXTURE + "/b:b_test"],
            go_mod = FIXTURE + ":go.mod",
            **kwargs
        )
        gate = native.existing_rule(subject)
        cases.append((gate["advisory"], gate["require_scope"], kwargs.get("advisory", False), kwargs.get("require_scope", "any")))

    def impl(env):
        for advisory, require_scope, expected_advisory, expected_scope in cases:
            env.expect.that_bool(advisory).equals(expected_advisory)
            env.expect.that_str(require_scope).equals(expected_scope)

    unit_test(name = name, impl = impl)

def _test_gomutants_mutation_oses(name):
    cases = []
    for suffix, oses, caller in [
        ("linux", ["linux"], []),
        ("macos", ["macos"], []),
        ("windows", ["windows"], []),
        ("multiple", ["linux", "windows"], []),
        ("empty", [], []),
        ("combined", ["linux"], [Label("@platforms//cpu:arm64")]),
        ("caller_select", ["macos"], select({"@platforms//cpu:arm64": [], "//conditions:default": [Label("@platforms//:incompatible")]})),
    ]:
        subject = name + "_" + suffix
        util.helper_target(
            gomutants_test,
            name = subject,
            tests = [FIXTURE + "/a:a_test", FIXTURE + "/b:b_test"],
            go_mod = FIXTURE + ":go.mod",
            mutation_oses = oses,
            target_compatible_with = caller,
        )
        expected = caller + select(dict(
            [(Label("@platforms//os:" + os), []) for os in oses] +
            [("//conditions:default", [Label("@platforms//:incompatible")])],
        ))
        native.filegroup(name = subject + "_expected", target_compatible_with = expected)
        expected_value = str(native.existing_rule(subject + "_expected")["target_compatible_with"])
        for target in [subject, subject + ".tests_golangci_fixture_a", subject + ".tests_golangci_fixture_b"]:
            cases.append((str(native.existing_rule(target)["target_compatible_with"]), expected_value))

    def impl(env):
        for actual, expected in cases:
            env.expect.that_str(actual).equals(expected)

    unit_test(name = name, impl = impl)

def _invalid_oses_impl(_ctx):
    mutation_os_constraints(["darwin"])
    return []

_invalid_oses = rule(implementation = _invalid_oses_impl)

def _test_mutation_oses_bad_name(name):
    util.helper_target(_invalid_oses, name = name + "_subject")
    analysis_test(
        name = name,
        impl = _expect_failure("mutation_oses: unknown OS 'darwin'; expected linux, macos, windows"),
        target = name + "_subject",
        expect_failure = True,
    )

def analysis_test_suite(name):
    test_suite(
        name = name,
        tests = [
            _test_arch_lint_source_outside_siblings,
            _test_arch_lint_without_go_sources,
            _test_binary_without_sources,
            _test_deadcode_without_go_targets,
            _test_follows_deps_and_embed,
            _test_go_targets_darwin,
            _test_go_targets_linux,
            _test_gomutants_flags_by_exec_os,
            _test_gomutants_forwards_gate_attrs,
            _test_gomutants_target_compatible_with,
            _test_gomutants_mutation_oses,
            _test_mutation_oses_bad_name,
            _test_library,
            _test_library_chosen_without_its_test,
            _test_library_linted_once,
            _test_library_tested_in_another_build,
            _test_linted_build_leaves_out_files_only,
            _test_linted_build_skips_tested_library,
            _test_lint_src_reaching_nothing,
            _test_main_repo_label,
            _test_nogo_checks_nothing,
            _test_nogo_checks_only_another_repository,
            _test_nogo_follows_deps_and_embed,
            _test_scopes_to_go_mod,
            _test_skip_macos_covers,
            _test_skip_macos_darwin,
            _test_skip_macos_linux,
            _test_untested_library_linted_once,
            _test_scan_source_outside_module,
            _test_scan_tags,
            _test_tidy_proxy_not_a_proxy,
            _test_tidy_source_outside_module,
        ],
    )
