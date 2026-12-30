# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Draw the images of each `.d2` file in its own action, so that Bazel keeps them."""

load("@aspect_rules_js//js:defs.bzl", "js_binary")

def _images_impl(ctx):
    files = {file.short_path: file for file in ctx.files.srcs}
    package = ctx.label.package + "/"
    imports = {package + name: [package + i for i in names] for name, names in ctx.attr.imports.items()}
    unknown = [f for name, names in imports.items() for f in [name] + names if f not in files]
    if unknown:
        fail("imports names files that aren't in srcs: " + ", ".join(unknown))

    outputs = []
    for name, file in files.items():
        if not name.endswith(".d2"):
            continue
        inputs = [file] + [files[i] for i in imports.get(name, [])]

        # The images have the hash of their source in their names, so the action
        # declares their folder.
        out = ctx.actions.declare_directory(ctx.label.name + "/" + name.replace("/", "_"))
        args = ctx.actions.args()
        args.add(out.path)
        for i in inputs:
            args.add(i.short_path)
            args.add(i.path)
        ctx.actions.run(
            arguments = [args],
            env = {"BAZEL_BINDIR": ctx.bin_dir.path},
            executable = ctx.attr.draw[DefaultInfo].files_to_run,
            inputs = inputs,
            mnemonic = "D2Images",
            outputs = [out],
            progress_message = "Drawing " + name,
        )
        outputs.append(out)
    return [DefaultInfo(files = depset(outputs), runfiles = ctx.runfiles(outputs))]

_images = rule(
    implementation = _images_impl,
    attrs = {
        "draw": attr.label(cfg = "exec", executable = True, mandatory = True),
        "imports": attr.string_list_dict(),
        "srcs": attr.label_list(allow_files = True),
    },
)

def d2_images(name, srcs, imports = {}):
    """Draws the light and the dark SVG and PNG of each `.d2` file in `srcs`.

    Args:
        name: Target name, and the folder of the images, with one folder in it for each file.
        srcs: Files, of which only the `.d2` files are drawn.
        imports: For a `.d2` file that imports others, all that it imports, directly or not.
            The names start in this package. An action sees no other file.
    """
    js_binary(
        name = name + "_draw",
        data = [":node_modules/@afakt/starlight-d2"],
        entry_point = "d2-draw.mjs",
    )
    _images(
        name = name,
        srcs = srcs,
        draw = ":" + name + "_draw",
        imports = imports,
    )
