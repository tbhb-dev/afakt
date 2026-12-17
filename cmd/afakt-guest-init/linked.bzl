# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check the actual linker inputs. go version -m only identifies modules."""

load("@rules_go//go:def.bzl", "GoArchive")

def _linked_impl(ctx):
    archive = ctx.attr.binary[GoArchive]
    prefix = "go.tbhb.dev/afakt/internal/"
    allowed = [prefix + "support/" + name for name in ["errs", "files", "process", "muxconn"]]
    for dep in archive.transitive.to_list():
        if dep.label == archive.data.label:
            continue
        path = dep.importpath
        if path not in allowed and not path.startswith(prefix + "guest/") and not path.startswith(prefix + "domain/"):
            fail("guest links forbidden package " + path)
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.write(script, "#!/usr/bin/env bash\nexit 0\n", is_executable = True)
    return [DefaultInfo(executable = script, runfiles = ctx.runfiles(files = ctx.files.binary))]

linked_test = rule(
    implementation = _linked_impl,
    test = True,
    attrs = {"binary": attr.label(providers = [GoArchive], mandatory = True)},
)
