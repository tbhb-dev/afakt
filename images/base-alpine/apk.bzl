# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Fetch the Alpine packages that the lock file names, each by its hash."""

def _apk_lock_impl(ctx):
    lock = json.decode(ctx.read(ctx.attr.lock))
    groups = {}
    for folder, arches in [("", lock["packages"]), ("tools/", lock["tools"])]:
        for arch, packages in arches.items():
            for package, sha256 in packages.items():
                output = "%s%s/%s.apk" % (folder, arch, package)
                ctx.download(
                    url = "%s/%s/%s.apk" % (lock["repository"], arch, package),
                    output = output,
                    sha256 = sha256,
                )
                groups.setdefault("tools" if folder else arch, []).append(output)
    ctx.file("BUILD.bazel", "".join([
        "filegroup(name = %r, srcs = %r, visibility = [\"//visibility:public\"])\n" % (name, files)
        for name, files in groups.items()
    ]))

apk_lock = repository_rule(
    implementation = _apk_lock_impl,
    attrs = {"lock": attr.label(mandatory = True)},
)
