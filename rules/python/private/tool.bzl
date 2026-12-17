# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`python_tool` with the root module's environment as its default."""

load("@afakt_rules//runtime:defs.bzl", _python_tool = "python_tool")

# Internal: consumers load //:defs.bzl.
visibility("//...")

DEFAULT_ENV = Label("@afakt_python//:env")
TOOLS_ENV = Label("@afakt_python_tools//:env")

def python_tool(name, python_env = DEFAULT_ENV, **kwargs):
    """An executable that runs one tool of a locked Python environment.

    See `@afakt_rules//runtime:defs.bzl`. The environment defaults to the
    root module's (`@afakt_python//:env`).

    Args:
        name: Target name.
        python_env: The environment.
        **kwargs: Passed to afakt_rules' `python_tool`.
    """
    _python_tool(name = name, python_env = python_env, **kwargs)
