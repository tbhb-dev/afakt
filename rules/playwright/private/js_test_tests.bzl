# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Unit tests of the arguments that playwright_js_test refuses.

The macro's fail() runs in the loading phase, where an analysis test can't
catch it, so these test the function behind it.
"""

load("@bazel_skylib//lib:unittest.bzl", "asserts", "unittest")
load(":js_test.bzl", "reserved_error")

def _reserved_impl(ctx):
    env = unittest.begin(ctx)
    for key in ["AFAKT_PLAYWRIGHT_BROWSERS", "AFAKT_PLAYWRIGHT_HELPER"]:
        asserts.equals(env, "env: playwright_js_test sets {} itself".format(key), reserved_error({key: "x"}, {}))
    for value in [True, False]:
        asserts.equals(
            env,
            "patch_node_fs: playwright_js_test sets it to False itself",
            reserved_error({}, {"patch_node_fs": value}),
        )
    return unittest.end(env)

_reserved_test = unittest.make(_reserved_impl)

def _allowed_impl(ctx):
    env = unittest.begin(ctx)
    asserts.equals(env, None, reserved_error({}, {}))
    asserts.equals(env, None, reserved_error({"OTHER": "x"}, {"shard_count": 4}))
    return unittest.end(env)

_allowed_test = unittest.make(_allowed_impl)

def js_test_test_suite(name):
    unittest.suite(name, _allowed_test, _reserved_test)
