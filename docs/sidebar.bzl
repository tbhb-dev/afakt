# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Gather the sidebar settings of the docs folders."""

load("@bazel_lib//lib:copy_to_bin.bzl", "copy_to_bin")

def sidebar_configs():
    """Every `_sidebar.yaml` in this package and, recursively, in its subpackages.

    A glob stops at a folder with its own BUILD file. Such a folder has to call
    this macro too, or the analysis of `//docs` fails and names the folder.
    """
    package = native.package_name()
    copy_to_bin(
        name = "sidebar_configs",
        srcs = native.glob(["**/_sidebar.yaml"], allow_empty = True) + [
            "//{}/{}:sidebar_configs".format(package, sub)
            for sub in native.subpackages(include = ["**"], allow_empty = True)
        ],
        visibility = ["//docs:__subpackages__"],
    )
