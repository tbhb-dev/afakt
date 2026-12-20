# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Exercise the workload images with a known af build label."""

load("@rules_shell//shell:sh_test.bzl", "sh_test")

def af_tests():
    """Check the af layer and version in both Linux images."""
    for arch in ["amd64", "arm64_v8"]:
        sh_test(
            name = "af_" + arch + "_test",
            srcs = ["//images/af:version_test.sh"],
            args = [
                "$(rootpath :%s)" % arch,
                arch,
                "$(rootpath //images/af:expected)",
            ],
            data = [
                ":" + arch,
                "//images/af:expected",
            ],
            tags = ["local", "manual"] if arch == "arm64_v8" else ["local"],
            target_compatible_with = ["@platforms//os:linux"],
        )
