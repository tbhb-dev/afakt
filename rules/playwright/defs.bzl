# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Public API of afakt_rules_playwright.

`@afakt_rules_playwright//:chromium` is the current platform's pinned Chromium
headless shell. Its default output is one file holding the browsers'
PLAYWRIGHT_BROWSERS_PATH directory relative to the runfiles root, and its
runfiles are the browsers. `playwright_js_test` is a `js_test` that has both
and gets the file's location in AFAKT_PLAYWRIGHT_BROWSERS. A rule reads the
same directory from PlaywrightBrowsersInfo.

`@afakt_rules_playwright//:browsers_path` is a JavaScript module whose
`browsersPath(pathFile)` turns that location into the browsers' real
directory. A test sets it as PLAYWRIGHT_BROWSERS_PATH before Playwright
starts; the macro's documentation has the lines for that. The runfiles
tree links each file, and the path to the browser through it can run past
Windows' MAX_PATH, where CreateProcess then fails; under the real directory
the path is far shorter. It throws, naming the path, when the browsers
aren't there.

On Windows, Bazel makes no runfiles tree unless asked, and the browsers must
sit in one: a consumer sets `common:windows --enable_runfiles` (with
`startup --windows_enable_symlinks`, so the tree holds links, not copies), as
this module's e2e smoke module does. The target is compatible with linux
arm64 and x86_64, macOS arm64 and Windows x86_64, and incompatible
elsewhere, so a test that depends on it is skipped there.

The browsers belong to playwright-core PLAYWRIGHT_VERSION, which a consumer's
own `playwright` or `playwright-core` must match: another release looks for
another revision directory and doesn't find it.
"""

load("//private:browsers.bzl", _CHROMIUM_HEADLESS_SHELL_REVISION = "CHROMIUM_HEADLESS_SHELL_REVISION", _PLAYWRIGHT_VERSION = "PLAYWRIGHT_VERSION")
load("//private:browsers_rule.bzl", _PlaywrightBrowsersInfo = "PlaywrightBrowsersInfo")
load("//private:js_test.bzl", _playwright_js_test = "playwright_js_test")

CHROMIUM_HEADLESS_SHELL_REVISION = _CHROMIUM_HEADLESS_SHELL_REVISION
PLAYWRIGHT_VERSION = _PLAYWRIGHT_VERSION
PlaywrightBrowsersInfo = _PlaywrightBrowsersInfo
playwright_js_test = _playwright_js_test
