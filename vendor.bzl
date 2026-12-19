# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Build vendored libraries only in the configurations their consumers need."""

load("@rules_go//go:def.bzl", "go_library")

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
