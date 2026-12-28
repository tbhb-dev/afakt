# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Analysis tests: which targets the golangci-lint aspect lints, and the
rules' validation."""

load("@afakt_rules//quality:defs.bzl", "mutation_os_constraints")
load("@rules_go//go:def.bzl", "go_binary")
load("@rules_testing//lib:analysis_test.bzl", "analysis_test", "test_suite")
load("@rules_testing//lib:truth.bzl", "matching")
load("@rules_testing//lib:unit_test.bzl", "unit_test")
load("@rules_testing//lib:util.bzl", "util")
load("//:defs.bzl", "GolangciLintInfo", "go_arch_lint_test", "go_deadcode_test", "go_fix_test", "go_mod_scan_test", "go_mod_tidy_test", "golangci_lint_aspect_factory", "gomutants_test")
load("//private:golangci_lint.bzl", "main_repo_label")
load("//private:gomutants.bzl", "default_flags")
load("//tests/golangci:linters.bzl", "fixture_lint", "fixture_lint_test")
load("//tests/siblings:linters.bzl", "app_lint")

FIXTURE = "//tests/golangci/fixture"

tests_only_lint = golangci_lint_aspect_factory(
    config = Label("//tests/golangci/fixture:.golangci.yml"),
    rule_kinds = ["go_test"],
)

def _reports_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [t[GolangciLintInfo].reports for t in ctx.attr.deps]))]

def _reports_rule(aspect):
    return rule(
        implementation = _reports_impl,
        attrs = {"deps": attr.label_list(aspects = [aspect])},
    )

# The reports an aspect makes for `deps`, as default outputs.
fixture_reports = _reports_rule(fixture_lint)
tests_only_reports = _reports_rule(tests_only_lint)
app_reports = _reports_rule(app_lint)

def _report_files(*names):
    predicates = []
    for name in names:
        predicates.append(matching.str_matches("*/{}.golangci-lint-*.txt".format(name)))
        predicates.append(matching.str_matches("*/{}.golangci-lint-*.covers".format(name)))
    return predicates

def _expect_reports(*names):
    def impl(env, target):
        paths = [f.short_path for f in target[DefaultInfo].files.to_list()]
        env.expect.that_collection(paths).contains_exactly_predicates(_report_files(*names))

    return impl

def _test_library(name):
    util.helper_target(fixture_reports, name = name + "_subject", deps = [FIXTURE + "/clean"])
    analysis_test(name = name, impl = _expect_reports("clean"), target = name + "_subject")

def _test_library_linted_once(name):
    """A library with a test, in builds with and without cgo, takes one full lint."""
    _expect_read(name, ["builds:builds_test", "builds/pure"], ["builds cgo", "builds_test", "pure"])

def _test_untested_library_linted_once(name):
    """Without a test, one of the two builds takes the full lint."""
    _expect_read(name, ["builds", "builds/pure"], ["builds", "builds cgo", "pure"])

def _expect_read(name, srcs, reports):
    util.helper_target(fixture_lint_test, name = name + "_subject", srcs = ["{}/{}".format(FIXTURE, t) for t in srcs])

    def impl(env, target):
        read = [
            f.basename.partition(".golangci-lint-")[0] + (" cgo" if f.basename.endswith(".cgo.txt") else "")
            for f in target[DefaultInfo].default_runfiles.files.to_list()
            if ".golangci-lint-" in f.basename and f.extension == "txt"
        ]
        env.expect.that_collection(read).contains_exactly(reports)

    analysis_test(name = name, impl = impl, target = name + "_subject")

def _test_follows_deps_and_embed(name):
    util.helper_target(fixture_reports, name = name + "_subject", deps = [FIXTURE + "/b:b_test"], testonly = True)
    analysis_test(name = name, impl = _expect_reports("a", "b", "b_test"), target = name + "_subject")

def _test_binary_without_sources(name):
    # A binary that only embeds a library has nothing of its own to lint.
    util.helper_target(
        go_binary,
        name = name + "_binary",
        embed = [FIXTURE + "/clean"],
        tags = ["manual"],
    )
    util.helper_target(fixture_reports, name = name + "_subject", deps = [":" + name + "_binary"])
    analysis_test(name = name, impl = _expect_reports("clean"), target = name + "_subject")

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

def _skip_macos_test(name, platform, names):
    util.helper_target(fixture_reports, name = name + "_subject", deps = [FIXTURE + "/b:b_cgo_test"], testonly = True)
    analysis_test(
        name = name,
        impl = _expect_reports(*names),
        target = name + "_subject",
        config_settings = _on(platform),
    )

def _test_skip_macos_linux(name):
    _skip_macos_test(name, "linux_amd64", ["a", "b", "b_cgo_test"])

# The test's report stays, to say which files it covers.
def _test_skip_macos_darwin(name):
    _skip_macos_test(name, "darwin_arm64", ["b_cgo_test"])

def _test_rule_kinds(name):
    util.helper_target(tests_only_reports, name = name + "_subject", deps = [FIXTURE + "/b:b_test"], testonly = True)
    analysis_test(name = name, impl = _expect_reports("b_test"), target = name + "_subject")

def _test_scopes_to_go_mod(name):
    util.helper_target(app_reports, name = name + "_subject", deps = ["//tests/siblings/app/label:label_test"], testonly = True)
    analysis_test(name = name, impl = _expect_reports("label", "label_test"), target = name + "_subject")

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

def _test_fix_without_go_sources(name):
    util.helper_target(
        go_fix_test,
        name = name + "_subject",
        srcs = [FIXTURE + ":repo_files"],
        go_mod = FIXTURE + ":go.mod",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("srcs reach no Go source of the main repository"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_fix_source_outside_module(name):
    util.helper_target(
        go_fix_test,
        name = name + "_subject",
        srcs = ["//tests/gofix/outdated"],
        go_mod = "//tests/gofix/modern:go.mod",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("tests/gofix/outdated/outdated.go is not in the module directory *tests/gofix/modern/"),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_fix_proxy_not_a_proxy(name):
    util.helper_target(
        go_fix_test,
        name = name + "_subject",
        srcs = ["//tests/gofix/modern"],
        go_mod = "//tests/gofix/modern:go.mod",
        proxy = "//tests/gofix/modern:go.mod",
        tags = ["manual"],
    )
    analysis_test(
        name = name,
        impl = _expect_failure("proxy must be a go_mod_proxy repository's :proxy target"),
        target = name + "_subject",
        expect_failure = True,
    )

# The fixture packages that each part reads, in order. The roots of the second
# set add two packages to the first, and leave no part empty.
_FEW_PARTS = [["a"], ["b"], ["clean"], []]

_MORE_PARTS = [["a", "targets/child"], ["b"], ["clean"], ["targets"]]

def _report_parts_test(name, roots, expected):
    # The binary builds `clean` in a second Go configuration.
    util.helper_target(
        go_binary,
        name = name + "_windows",
        embed = [FIXTURE + "/clean"],
        goarch = "arm64",
        goos = "windows",
        pure = "on",
    )
    subjects = {}
    for subject, attrs in [("whole", {})] + [("part%d" % i, {"report_part": i, "report_parts": 4}) for i in range(4)]:
        util.helper_target(
            fixture_lint_test,
            name = name + "_" + subject,
            srcs = [FIXTURE + "/b:b_test", FIXTURE + "/clean", ":" + name + "_windows"] + roots,
            testonly = True,
            **attrs
        )
        subjects[subject] = name + "_" + subject

    def impl(env, targets):
        def reports(target, extension):
            files = target[DefaultInfo].default_runfiles.files.to_list()
            return [f for f in files if f.extension == extension]

        def package(report):
            return report.owner.package.removeprefix("tests/golangci/fixture/")

        whole = reports(targets.whole, "txt")

        # One report of `clean` for each of the two configurations.
        env.expect.that_int(len([f for f in whole if package(f) == "clean"])).equals(2)
        parts = [reports(getattr(targets, "part%d" % i), "txt") for i in range(4)]

        # Full paths as often as the whole has them, so a part shares none with another.
        env.expect.that_collection([f.path for part in parts for f in part]).contains_exactly([f.path for f in whole])
        for i in range(4):
            env.expect.that_collection({package(f): True for f in parts[i]}.keys()).contains_exactly(expected[i])

            # Each part still refuses a file that nothing lints.
            env.expect.that_collection([f.path for f in reports(getattr(targets, "part%d" % i), "covers")]).contains_exactly(
                [f.path for f in reports(targets.whole, "covers")],
            )

    analysis_test(name = name, impl = impl, targets = subjects)

def _test_report_parts(name):
    # Only `a`, `b` and `clean`, so the last part is empty.
    _report_parts_test(name, [], _FEW_PARTS)

def _test_report_parts_more_roots(name):
    # Roots beside the main ones, as the images' are, with two more packages.
    _report_parts_test(name, [FIXTURE + "/targets:go_targets"], _MORE_PARTS)

def _invalid_part_test(name, part, parts):
    util.helper_target(
        fixture_lint_test,
        name = name + "_subject",
        srcs = [FIXTURE + "/clean"],
        report_part = part,
        report_parts = parts,
    )
    analysis_test(
        name = name,
        impl = _expect_failure("report_part is {}, and must be at least 0 and below report_parts, which is {}".format(part, parts)),
        target = name + "_subject",
        expect_failure = True,
    )

def _test_report_part_too_high(name):
    _invalid_part_test(name, 4, 4)

def _test_report_part_negative(name):
    _invalid_part_test(name, -1, 4)

def _test_report_parts_none(name):
    _invalid_part_test(name, 0, 0)

def analysis_test_suite(name):
    test_suite(
        name = name,
        tests = [
            _test_arch_lint_source_outside_siblings,
            _test_arch_lint_without_go_sources,
            _test_binary_without_sources,
            _test_deadcode_without_go_targets,
            _test_fix_proxy_not_a_proxy,
            _test_fix_source_outside_module,
            _test_fix_without_go_sources,
            _test_follows_deps_and_embed,
            _test_go_targets_darwin,
            _test_go_targets_linux,
            _test_gomutants_flags_by_exec_os,
            _test_gomutants_forwards_gate_attrs,
            _test_gomutants_target_compatible_with,
            _test_gomutants_mutation_oses,
            _test_mutation_oses_bad_name,
            _test_report_part_negative,
            _test_report_part_too_high,
            _test_report_parts,
            _test_report_parts_more_roots,
            _test_report_parts_none,
            _test_library,
            _test_library_linted_once,
            _test_lint_src_reaching_nothing,
            _test_main_repo_label,
            _test_rule_kinds,
            _test_scopes_to_go_mod,
            _test_skip_macos_darwin,
            _test_skip_macos_linux,
            _test_untested_library_linted_once,
            _test_scan_source_outside_module,
            _test_scan_tags,
            _test_tidy_proxy_not_a_proxy,
            _test_tidy_source_outside_module,
        ],
    )
