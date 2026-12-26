# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The js_test behind playwright_js_test."""

load("@aspect_rules_js//js:defs.bzl", "js_test")

# Internal: consumers load //:defs.bzl.
visibility("//...")

_BROWSERS = Label("//:chromium")
_HELPER = Label("//:browsers_path")

_ENV = {
    "AFAKT_PLAYWRIGHT_BROWSERS": "$(rlocationpath {})".format(_BROWSERS),
    "AFAKT_PLAYWRIGHT_HELPER": "$(rlocationpath {})".format(_HELPER),
}

def reserved_error(env, attrs):
    """Why a caller's arguments clash with what the macro sets, or None.

    Args:
        env: The caller's `env`.
        attrs: The caller's further arguments, by name.

    Returns:
        An error message, or None.
    """
    for key in _ENV:
        if key in env:
            return "env: playwright_js_test sets {} itself".format(key)
    if "patch_node_fs" in attrs:
        return "patch_node_fs: playwright_js_test sets it to False itself"
    return None

def playwright_js_test(name, entry_point, data = [], env = {}, size = "large", chdir = None, **kwargs):
    """A `js_test` that can start the pinned Chromium.

    The test finds the browsers through two variables, both paths relative to
    the runfiles root: `AFAKT_PLAYWRIGHT_HELPER` is the `:browsers_path`
    module, and `AFAKT_PLAYWRIGHT_BROWSERS` is what its `browsersPath` takes.
    It sets the result as PLAYWRIGHT_BROWSERS_PATH before it imports
    Playwright:

        const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
        const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
        process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
        const { chromium } = await import("playwright")

    Args:
        name: Target name.
        entry_point: The test's JavaScript file.
        data: The test's other files, with the caller's own `playwright` or
            `playwright-core` at PLAYWRIGHT_VERSION.
        env: More environment variables. The two above are refused.
        size: The test's size.
        chdir: The working directory, relative to the repository root. The
            default is the caller's package.
        **kwargs: Passed to `js_test`, except `patch_node_fs`, which is
            refused.
    """
    error = reserved_error(env, kwargs)
    if error:
        fail(error)
    js_test(
        name = name,
        size = size,
        chdir = native.package_name() if chdir == None else chdir,
        data = data + [_HELPER, _BROWSERS],
        entry_point = entry_point,
        env = env | _ENV,
        # Playwright follows the browsers' links to their real paths;
        # rules_js's fs patch would keep the link paths instead.
        patch_node_fs = False,
        **kwargs
    )
