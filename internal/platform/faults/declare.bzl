# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`fault_declarations`: the faults of a module, made from their pages."""

load("@rules_go//go:def.bzl", "go_library")

# A fault's ID is the name of its page here, without the ending.
_PAGES = "docs/src/content/docs/knowledge/engineering/faults/"

# The trees whose faults folders can have declarations. No two of them list one ID.
_TREES = ("internal/modules/", "internal/platform/")

def _declarations_impl(ctx):
    folder = ctx.label.package
    if not folder.startswith(_TREES) or not folder.endswith("/faults"):
        fail("{}: fault_declarations goes into a folder named faults below {}".format(ctx.label, " or ".join(_TREES)))

    pages = {
        f.basename.removesuffix(".md"): f
        for f in ctx.files.pages
        if f.short_path == _PAGES + f.basename and f.extension == "md"
    }
    missing = [i for i in ctx.attr.ids if i not in pages]
    if missing:
        fail("{}: no fault page in {} for {}".format(ctx.label, _PAGES, ", ".join(missing)))
    listed = [pages[i] for i in ctx.attr.ids]
    if len({i: None for i in ctx.attr.ids}) != len(ctx.attr.ids):
        fail("{}: an ID is in the list twice".format(ctx.label))

    # The generator reads what the other modules list from their BUILD files.
    lists = [
        f
        for f in ctx.files.lists
        if f.basename == "BUILD.bazel" and f.short_path.startswith(_TREES) and f.dirname.endswith("/faults")
    ]
    own = [f for f in lists if f.dirname == folder]
    if len(own) != 1:
        fail("{}: the list has to be in {}/BUILD.bazel".format(ctx.label, folder))

    args = ctx.actions.args()
    args.add("gen-faults")
    args.add("-out", ctx.outputs.out)
    args.add("-own", own[0])
    args.add_all(listed, before_each = "-page")
    args.add_all([f for f in lists if f.dirname != folder])
    ctx.actions.run(
        executable = ctx.executable._generator,
        arguments = [args],
        inputs = listed + lists,
        outputs = [ctx.outputs.out],
        mnemonic = "GenFaults",
    )
    return [DefaultInfo(files = depset([ctx.outputs.out]))]

_declarations = rule(
    implementation = _declarations_impl,
    attrs = {
        "ids": attr.string_list(mandatory = True),
        "lists": attr.label(default = "//internal:repo_files", allow_files = True),
        "out": attr.output(mandatory = True),
        "pages": attr.label(default = "//docs:repo_files", allow_files = True),
        "_generator": attr.label(default = "//cmd/afakt-dev", executable = True, cfg = "exec"),
    },
)

def fault_declarations(*, ids, visibility = None):
    """Declares the faults that a module lists, as the package `faults`.

    The package has a variable for each fault, such as `ImageDownloadSlow` for
    `image-download-slow`, and `All`. The build fails for an ID without a fault
    page or with a retired one, and for an ID that another module lists too.

    Args:
        ids: The names of the fault pages, each as a string. The generator also
            reads them from the BUILD file, so write the list in this call.
        visibility: Who can import the package. By default, all of afakt.
    """
    _declarations(
        name = "declarations",
        ids = ids,
        out = "faults.gen.go",
    )
    go_library(
        name = "faults",
        srcs = ["faults.gen.go"],
        importpath = "go.tbhb.dev/afakt/" + native.package_name(),
        visibility = visibility or ["//:__subpackages__"],
        deps = [Label("//internal/platform/faults")],
    )
