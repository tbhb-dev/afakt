# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The generated files of one folder under api/."""

load("@bazel_lib//lib:copy_to_bin.bzl", "copy_to_bin")
load("@bazel_lib//lib:write_source_files.bzl", "write_source_files")

_APIGEN = "//cmd/apigen"
_GENERATOR = "@com_github_oapi_codegen_oapi_codegen_v2//cmd/oapi-codegen"

def api_types():
    """Writes gen/schema.json, gen/openapi.json and types.gen.go from the folder's *.json files.

    The `schemas` target holds those files for the docs site.

    gen/openapi.json also has the operations of paths/*.json, if the folder has any.

    `bazel run` on the folder's generate target copies them into the source tree.
    """
    folder = native.package_name().removeprefix("api/")

    write_source_files(
        name = "generate",
        diff_test = False,
        files = {file: ":" + file for file in [
            "gen/openapi.json",
            "gen/schema.json",
            "types.gen.go",
        ]},
        visibility = ["//api:__pkg__"],
    )

    copy_to_bin(
        name = "schemas",
        srcs = native.glob(["*.json"]),
        visibility = ["//api:__pkg__"],
    )

    native.genrule(
        name = "documents",
        srcs = native.glob(["*.json"]) + native.glob(
            ["paths/*.json"],
            allow_empty = True,
        ) + [
            "//api:lint.json",
        ],
        outs = [
            "gen/openapi.json",
            "gen/schema.json",
        ],
        cmd = " ".join([
            "$(execpath %s)" % _APIGEN,
            "-api $$(dirname $(execpath //api:lint.json))",
            "-folder " + folder,
            "-schema $(execpath gen/schema.json)",
            "-openapi $(execpath gen/openapi.json)",
        ]),
        tools = [_APIGEN],
        # A test of the server compares gen/openapi.json with its answers.
        visibility = ["//:__subpackages__"],
    )

    native.genrule(
        name = "types",
        srcs = [
            "gen/openapi.json",
            "//api:oapi-codegen.yaml",
        ],
        outs = ["types.gen.go"],
        cmd = " ".join([
            "$(execpath %s)" % _GENERATOR,
            "-config $(execpath //api:oapi-codegen.yaml)",
            "-package " + folder.replace("/", ""),
            "-o $@",
            "$(execpath gen/openapi.json)",
            "&& $(execpath %s) -format $@" % _APIGEN,
        ]),
        tools = [
            _APIGEN,
            _GENERATOR,
        ],
    )
