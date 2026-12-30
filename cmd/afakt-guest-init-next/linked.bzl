# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check the actual linker inputs. go version -m only identifies modules."""

load("@rules_go//go:def.bzl", "GoArchive")

def _linked_impl(ctx):
    if bool(ctx.attr.allowed_packages) == bool(ctx.attr.forbidden_prefixes):
        fail("%s needs either allowed_packages or forbidden_prefixes" % ctx.label)
    archive = ctx.attr.binary[GoArchive]
    prefixes = tuple(ctx.attr.allowed_prefixes)
    forbidden = tuple(ctx.attr.forbidden_prefixes)
    for dep in archive.transitive.to_list():
        if dep.label == archive.data.label:
            continue
        path = dep.importpath
        listed = path in ctx.attr.allowed_packages or path.startswith(prefixes)
        if path.startswith(forbidden) if forbidden else not listed:
            fail("%s links forbidden package %s" % (ctx.attr.binary.label, path))
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    go = ctx.toolchains["@rules_go//go:toolchain"].sdk.go
    ctx.actions.write(script, "#!/usr/bin/env bash\nset -eu\n" + go.short_path + " version -m " + ctx.files.binary[0].short_path + "\n", is_executable = True)
    return [DefaultInfo(executable = script, runfiles = ctx.runfiles(files = ctx.files.binary + [go]))]

linked_test = rule(
    implementation = _linked_impl,
    test = True,
    toolchains = ["@rules_go//go:toolchain"],
    attrs = {
        "allowed_packages": attr.string_list(),
        "allowed_prefixes": attr.string_list(),
        "binary": attr.label(providers = [GoArchive], mandatory = True),
        # Instead of the allowed ones, for a program with many dependencies.
        "forbidden_prefixes": attr.string_list(),
    },
)
