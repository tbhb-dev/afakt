# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The generated files of the folders under api/: api_types for JSON Schema, api_group for a group of YAML files."""

load("@aspect_rules_js//js:defs.bzl", "js_run_binary")
load("@bazel_lib//lib:copy_to_bin.bzl", "copy_to_bin")
load("@bazel_lib//lib:write_source_files.bzl", "write_source_files")
load("@design_npm//api:@redocly/cli/package_json.bzl", redocly_cli = "bin")

# What a test of a joined file says when it fails.
OUT_OF_DATE = "A joined file under api/ is out of date. Run: bazelisk run //api:generate"
MISSING = "A joined file under api/ is missing. Run: bazelisk run //api:generate"

_APIGEN = "//cmd/apigen"
_REDOCLY_ENV = {"REDOCLY_SUPPRESS_NOTIFICATIONS": "true", "REDOCLY_TELEMETRY": "off"}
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

def api_group(uses = [], server = True):
    """One group of the API, from the YAML files of its folder, such as api/workers/v1.

    The targets:
      overlay: follows each $ref, and gives the types of other folders their Go packages.
      openapi: the joined file, which the bundler writes from index.yaml, once it passes the checks. It's
        built/openapi.yaml, so that no label of the build's file also names the file in Git.
      spec_test: the joined file has the structure that OpenAPI 3.2 asks for.
      joined_test: fails when openapi.yaml here is missing or differs from the built one.
      generate: `bazel run` writes openapi.yaml here, and gen.go into sdk/go/<group> and, for a group with a
        server, internal/httpapi/<group>. Its tests fail when a gen.go is out of date.

    Each of those Go folders has an oapi.cfg.yaml, and a BUILD file that exports it and gen.go.

    Args:
      uses: the other groups whose files this one refers to. common is always one of them.
      server: whether the group has a server's interface. common has only types.
    """
    folder = native.package_name().removeprefix("api/")
    group = folder.split("/")[0]
    others = [other for other in ["common"] + uses if other != group]

    # A package below would hide its files from the check for files that nothing leads to. secrets/v1/data may,
    # whose JSON Schemas stay out of the joined file.
    for below in native.subpackages(include = ["**"], allow_empty = True):
        if folder + "/" + below != "secrets/v1/data":
            fail("api/%s/%s is a package of its own, so nothing checks its files: delete its BUILD file" % (folder, below))

    copy_to_bin(
        name = "files",
        srcs = native.glob(["**/*.json", "**/*.yaml", "**/*.yml"], allow_empty = True, exclude = ["openapi.yaml"]),
        visibility = ["//api:__subpackages__"],
    )
    files = [":files"] + ["//api/%s/v1:files" % other for other in others]

    # //api:schemas asks each folder for this. The docs site shows none of these files yet.
    native.filegroup(
        name = "schemas",
        visibility = ["//api:__pkg__"],
    )

    apigen = "$(execpath %s) -api $(BINDIR)/api -group %s" % (_APIGEN, folder)

    native.genrule(
        name = "overlay",
        srcs = files,
        outs = ["overlay.yaml"],
        cmd = apigen + " -out $@",
        tools = [_APIGEN],
    )

    # After the overlay, whose message for a missing file says what to do.
    js_run_binary(
        name = "bundle",
        srcs = files + [":overlay.yaml"],
        outs = ["bundle.yaml"],
        args = [
            "bundle",
            native.package_name() + "/index.yaml",
            "-o",
            native.package_name() + "/bundle.yaml",
        ],
        env = _REDOCLY_ENV,
        silent_on_success = False,
        tool = "//api:redocly",
    )

    native.genrule(
        name = "openapi",
        srcs = files + [
            ":bundle.yaml",
            "//api:lint",
        ],
        outs = ["built/openapi.yaml"],
        cmd = apigen + " -joined $(execpath :bundle.yaml) -out $@",
        tools = [_APIGEN],
        visibility = [
            "//api:__pkg__",
            "//sdk/ts:__pkg__",
        ],
    )

    # The spec rule set checks the structure alone, and no style.
    redocly_cli.redocly_test(
        name = "spec_test",
        size = "small",
        args = [
            "lint",
            native.package_name() + "/built/openapi.yaml",
            "--extends=spec",
        ],
        data = [":openapi"],
        env = _REDOCLY_ENV,
    )

    outputs = {"//sdk/go/%s:gen.go" % group: _go("sdk", group, "sdk/go/" + group)}
    if server:
        outputs["//internal/httpapi/%s:gen.go" % group] = _go("httpapi", group, "internal/httpapi/" + group)

    write_source_files(
        name = "joined",
        diff_test_failure_message = OUT_OF_DATE,
        file_missing_failure_message = MISSING,
        files = {"openapi.yaml": ":openapi"},
        visibility = ["//api:__pkg__"],
    )

    write_source_files(
        name = "generate",
        additional_update_targets = [":joined"],
        check_that_out_file_exists = False,
        files = outputs,
        suggested_update_target = "//api:generate",
        visibility = ["//api:__pkg__"],
    )

def _go(name, package, directory):
    """One gen.go, from the joined file and the oapi.cfg.yaml in directory."""
    config = "//%s:oapi.cfg.yaml" % directory
    output = "$$root/$(execpath %s.gen.go)" % name

    # The generator runs beside the overlay, because the configuration names it by a relative path.
    native.genrule(
        name = name,
        srcs = [
            ":openapi",
            ":overlay.yaml",
            config,
        ],
        outs = [name + ".gen.go"],
        cmd = " ".join([
            "root=$$PWD && cd $(RULEDIR) &&",
            "$$root/$(execpath %s)" % _GENERATOR,
            "-config $$root/$(execpath %s)" % config,
            "-package " + package,
            "-o " + output,
            "built/openapi.yaml &&",
            "$$root/$(execpath %s) -generated " % _APIGEN + output,
        ]),
        tools = [
            _APIGEN,
            _GENERATOR,
        ],
    )

    return ":%s.gen.go" % name
