# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guest images and unsigned packs for the separate signing step."""

load("@rules_shell//shell:sh_test.bzl", "sh_test")

def guest_kernel(name):
    """Declare the kernel, its packs and an independent config test."""
    configs = ["common.config", name + ".config"]
    packs = ["docker", "fuse"]
    if name != "hyperv-amd64":
        configs.append("virtio.config")
    if name == "vz-arm64":
        packs.append("gpu-virtio")
    args = [name] + ["$(location %s)" % f for f in configs]
    sh_test(
        name = name + "_config_test",
        srcs = ["config_test.sh"],
        args = args,
        data = configs,
    )
    native.genrule(
        name = name,
        srcs = configs + ["build.sh", "config_test.sh", "non-production-test.pem", ":verified_source"],
        outs = [name + "/kernel"] + [name + "/" + p + ".cpio.gz" for p in packs],
        cmd = "bash $(location build.sh) $(RULEDIR)/%s $(location :verified_source) $(location non-production-test.pem) $(location config_test.sh) %s" % (name, " ".join(args)),
        tags = ["manual"],
        exec_compatible_with = ["@platforms//os:linux"],
    )
