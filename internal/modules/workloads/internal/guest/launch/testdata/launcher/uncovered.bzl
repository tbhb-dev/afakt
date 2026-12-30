# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Builds a program as a run without coverage builds it.

A coverage run instruments every main package below internal, and such a
program warns on stderr at every start. The tests of the launcher read what it
prints.
"""

def _no_coverage_impl(_settings, _attr):
    return {"@rules_go//go/config:cover_packages": []}

_no_coverage = transition(
    implementation = _no_coverage_impl,
    inputs = [],
    outputs = ["@rules_go//go/config:cover_packages"],
)

def _uncovered_impl(ctx):
    program = ctx.actions.declare_file(ctx.label.name)
    ctx.actions.symlink(output = program, target_file = ctx.executable.binary, is_executable = True)

    return [DefaultInfo(executable = program, runfiles = ctx.runfiles([program]))]

uncovered = rule(
    implementation = _uncovered_impl,
    attrs = {
        "binary": attr.label(
            cfg = _no_coverage,
            doc = "The program to build.",
            executable = True,
            mandatory = True,
        ),
    },
    doc = "A program that no coverage run instruments.",
    executable = True,
)
