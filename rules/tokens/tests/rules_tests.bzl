# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Unit tests for the checks the rules run when loaded.

The rules are macros, so their fail() runs in the loading phase, where an
analysis test can't catch it. The checks are functions, tested here; the
macros fail with exactly the messages they return.
"""

load("@rules_testing//lib:test_suite.bzl", "test_suite")
load("//private:tokens.bzl", "alias_rules_error", "checks_error", "contrast_error", "main_repo_file_error", "name_error", "radix_palette_files", "radix_scales_error")

def _test_contrast_valid(env):
    pairs = [
        {"background": "color.surface", "foreground": "color.text"},
        {"background": "color.surface", "foreground": "color.accent", "large_text": True},
    ]
    env.expect.that_bool(contrast_error(pairs, "AA") == None).equals(True)
    env.expect.that_bool(contrast_error([], "AAA") == None).equals(True)

def _test_contrast_level(env):
    env.expect.that_str(contrast_error([], "A")).equals("contrast_level: \"A\" isn't a WCAG 2 level; use AA or AAA")

def _test_contrast_missing_key(env):
    error = contrast_error([{"foreground": "color.text"}], "AA")
    env.expect.that_str(error).equals("contrast[0]: background must be a token id, a pattern or a list of them, such as color.text or color.fg.*")

def _test_contrast_unknown_key(env):
    error = contrast_error([{"background": "b", "fg": "f", "foreground": "f"}], "AA")
    env.expect.that_str(error).contains("unknown key \"fg\"")

def _test_contrast_not_a_dict(env):
    env.expect.that_str(contrast_error(["color.text"], "AA")).contains("expected a dict")

def _test_contrast_large_text(env):
    error = contrast_error([{"background": "b", "foreground": "f", "large_text": "yes"}], "AA")
    env.expect.that_str(error).equals("contrast[0]: large_text must be True or False")

def _test_contrast_patterns(env):
    pairs = [{"background": "color.surface*", "foreground": ["color.fg.*", "!color.fg.inverse*"]}]
    env.expect.that_bool(contrast_error(pairs, "AA") == None).equals(True)

def _test_contrast_bad_patterns(env):
    shape = "contrast[0]: foreground must be a token id, a pattern or a list of them, such as color.text or color.fg.*"
    for foreground in ["", "!", [], ["a", ""], ["a", 1], {"a": "b"}]:
        error = contrast_error([{"background": "b", "foreground": foreground}], "AA")
        env.expect.that_str(error).equals(shape)

def _test_contrast_only_exclusions(env):
    error = contrast_error([{"background": ["!a", "!b"], "foreground": "f"}], "AA")
    env.expect.that_str(error).equals("contrast[0]: background needs a pattern without !, since ! only excludes")

def _test_alias_rules_valid(env):
    rules = [
        {"targets": ["*", "!docs.*"], "tokens": "docs.*"},
        {"not_values_of": "palette.red.*", "targets": "color.*", "tokens": ["docs.diagram.*"]},
    ]
    env.expect.that_bool(alias_rules_error(rules) == None).equals(True)
    env.expect.that_bool(alias_rules_error([]) == None).equals(True)

def _test_alias_rules_not_a_dict(env):
    env.expect.that_str(alias_rules_error(["docs.*"])).equals("alias_rules[0]: expected a dict with tokens and targets, got \"docs.*\"")

def _test_alias_rules_unknown_key(env):
    error = alias_rules_error([{"target": "a", "tokens": "b"}])
    env.expect.that_str(error).equals("alias_rules[0]: unknown key \"target\"; the keys are not_values_of, targets, tokens")

def _test_alias_rules_missing_key(env):
    shape = " must be a token id, a pattern or a list of them, such as color.text or color.fg.*"
    env.expect.that_str(alias_rules_error([{"targets": "a"}])).equals("alias_rules[0]: tokens" + shape)
    env.expect.that_str(alias_rules_error([{"tokens": "a"}])).equals("alias_rules[0]: targets" + shape)

def _test_alias_rules_empty_not_values_of(env):
    error = alias_rules_error([{"not_values_of": [], "targets": "a", "tokens": "b"}])
    env.expect.that_str(error).contains("alias_rules[0]: not_values_of must be a token id")

def _test_checks(env):
    env.expect.that_bool(checks_error([], []) == None).equals(True)
    env.expect.that_bool(checks_error(["*.fg", "!docs.*"], "base.tokens.json") == None).equals(True)
    env.expect.that_str(checks_error("", [])).equals("contrast_covers: must be a token id, a pattern or a list of them, such as color.text or color.fg.*")
    env.expect.that_str(checks_error([], [""])).equals("raw_values: must be a file, a pattern or a list of them, such as base.tokens.json or radix/*")
    env.expect.that_str(checks_error([], "!a.json")).equals("raw_values: needs a pattern without !, since ! only excludes")

def _test_scales_valid(env):
    env.expect.that_bool(radix_scales_error(["blue", "slate"]) == None).equals(True)

def _test_scales_alpha(env):
    error = radix_scales_error(["blueA"])
    env.expect.that_str(error).contains("\"blueA\" isn't a Radix Colors solid scale (alpha scales aren't supported); the scales are amber, blue,")

def _test_scales_empty(env):
    env.expect.that_str(radix_scales_error([])).equals("scales: name at least one Radix Colors scale")

def _test_scales_twice(env):
    env.expect.that_str(radix_scales_error(["blue", "blue"])).equals("scales: a scale is listed twice")

def _test_palette_files(env):
    env.expect.that_collection(radix_palette_files(["blue"])).contains_exactly([
        "blue.light.tokens.json",
        "blue.light.tokens.json.license",
        "blue.dark.tokens.json",
        "blue.dark.tokens.json.license",
    ]).in_order()

def _test_main_repo_file(env):
    env.expect.that_bool(main_repo_file_error("resolver", Label("@@//other:a.resolver.json")) == None).equals(True)
    env.expect.that_str(main_repo_file_error("resolver", Label("@@x+//:a.json"))).equals(
        "resolver: @@x+//:a.json must be a file in the main repository",
    )

def _test_names(env):
    env.expect.that_bool(name_error({"mode_modifier": "color-scheme_2", "palette": "", "prefix": ""}) == None).equals(True)
    env.expect.that_str(name_error({"prefix": "tb hb"})).equals("prefix: \"tb hb\" may hold only letters, digits, - and _")
    env.expect.that_str(name_error({"theme_modifier": ""})).equals("theme_modifier: expected a name, got \"\"")
    env.expect.that_str(name_error({"dark": "night'"})).equals("dark: \"night'\" may hold only letters, digits, - and _")

def rules_test_suite(name):
    test_suite(
        name = name,
        basic_tests = [
            _test_alias_rules_empty_not_values_of,
            _test_alias_rules_missing_key,
            _test_alias_rules_not_a_dict,
            _test_alias_rules_unknown_key,
            _test_alias_rules_valid,
            _test_checks,
            _test_contrast_bad_patterns,
            _test_contrast_large_text,
            _test_contrast_level,
            _test_contrast_missing_key,
            _test_contrast_not_a_dict,
            _test_contrast_only_exclusions,
            _test_contrast_patterns,
            _test_contrast_unknown_key,
            _test_contrast_valid,
            _test_main_repo_file,
            _test_names,
            _test_palette_files,
            _test_scales_alpha,
            _test_scales_empty,
            _test_scales_twice,
            _test_scales_valid,
        ],
    )
