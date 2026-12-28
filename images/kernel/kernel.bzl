# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guest images and unsigned packs for the separate signing step."""

load("@rules_shell//shell:sh_test.bzl", "sh_test")

# Each pack is NAME.config plus NAME.modules; its archive is named for the profile, the part before "-".
_PACKS = {
    "virtio-amd64": ["docker", "kvm-amd64"],
    "hyperv-amd64": ["docker", "kvm-amd64"],
    "vz-arm64": ["docker", "gpu-virtio"],
}

def guest_kernel(name):
    """Declare the kernel, its packs and an independent config test."""
    packs = _PACKS[name]
    configs = ["common.config"]
    if name.endswith("-amd64"):
        configs.append("amd64.config")
    configs += [name + ".config"] + [p + ".config" for p in packs]
    modules = [p + ".modules" for p in packs]
    args = [name] + ["$(location %s)" % f for f in configs]
    sh_test(
        name = name + "_config_test",
        srcs = ["config_test.sh"],
        args = args,
        data = configs,
    )
    native.genrule(
        name = name,
        srcs = configs + modules + ["build.sh", "config_test.sh", "production.pem", ":verified_source"],
        outs = [name + "/kernel", name + "/SHA256SUMS"] + [name + "/" + p.split("-")[0] + ".cpio.gz" for p in packs],
        cmd = "bash $(location build.sh) $(RULEDIR)/%s $(location :verified_source) $(location production.pem) $(location config_test.sh) $(location :llvm) '$(locations :btf_packages)' %s" % (name, " ".join(args)),
        tags = ["manual"],
        tools = [":btf_packages", ":llvm"],
        visibility = ["//images/vm-base:__pkg__"],
        exec_compatible_with = ["@platforms//os:linux"],
    )
