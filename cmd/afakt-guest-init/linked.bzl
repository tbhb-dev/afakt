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
        if ctx.attr.forbidden:
            for package in ctx.attr.forbidden:
                if path == package or path.startswith(package + "/"):
                    fail("binary links forbidden package " + path)
            continue
        if path.startswith(("github.com/creack/pty", "github.com/hashicorp/yamux", "github.com/mdlayher/socket", "github.com/mdlayher/vsock", "golang.org/x/net/", "golang.org/x/sync/", "golang.org/x/sys/", "google.golang.org/protobuf/")):
            continue
        if path not in allowed and not path.startswith(prefix + "guest/") and not path.startswith(prefix + "domain/"):
            fail("guest links forbidden package " + path)
    script = ctx.actions.declare_file(ctx.label.name + ".sh")
    go = ctx.toolchains["@rules_go//go:toolchain"].sdk.go
    ctx.actions.write(script, "#!/usr/bin/env bash\nset -eu\n" + go.short_path + " version -m " + ctx.files.binary[0].short_path + "\n", is_executable = True)
    return [DefaultInfo(executable = script, runfiles = ctx.runfiles(files = ctx.files.binary + [go]))]

linked_test = rule(
    implementation = _linked_impl,
    test = True,
    toolchains = ["@rules_go//go:toolchain"],
    attrs = {"forbidden": attr.string_list(), "binary": attr.label(providers = [GoArchive], mandatory = True)},
)
