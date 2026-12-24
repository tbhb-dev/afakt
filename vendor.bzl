# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Build vendored code only in the configurations its consumers need."""

load("@rules_go//go:def.bzl", "go_binary", "go_library")
load("//vendor:containerd.bzl", "CONTAINERD_VERSION")

def vendored_library(**kwargs):
    """Keep platform-specific dependencies out of wildcard builds."""
    go_library(tags = ["manual"], **kwargs)

    # go_fix_test collects srcs through deps, but needs embedded data too.
    if "embedsrcs" in kwargs:
        native.filegroup(
            name = "embed_files",
            srcs = kwargs["embedsrcs"],
            visibility = ["//:__pkg__"],
        )

def vendored_binary(name, embed, **_generated):
    """Build a program of containerd for the guest, on each of its CPU types.

    Args:
      name: the program's name.
      embed: the library that Gazelle made of its main package.
      **_generated: what else Gazelle writes, such as a public visibility.
    """
    shim_tags = ["no_grpc"] if name == "containerd-shim-runc-v2" else []
    for arch in ["amd64", "arm64"]:
        go_binary(
            name = name + "_" + arch,
            embed = embed,
            gc_linkopts = ["-s", "-w"],
            goarch = arch,
            goos = "linux",
            # containerd's own tags for a static build, without the plugins that
            # third_party/vendor.sh excludes. Its shim speaks ttrpc only.
            gotags = ["netgo", "no_cri", "no_devmapper", "no_zfs", "osusergo", "static_build"] + shim_tags,
            pure = "on",
            tags = ["manual"],
            visibility = ["//images/vm-base:__pkg__"],
            x_defs = {"go.tbhb.dev/afakt/vendor/github.com/containerd/containerd/v2/version.Version": CONTAINERD_VERSION},
        )
