# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Expose nested module files as root labels despite Bazel package boundaries."""

def _files(ctx):
    root = ctx.workspace_root
    dirs = ["rules"]
    files = []
    for _ in range(100):
        if not dirs:
            break
        pending = dirs
        dirs = []
        for directory in pending:
            for entry in root.get_child(directory).readdir(watch = "yes"):
                if entry.basename.startswith((".bazel-", "bazel-")) or entry.basename in [".git", ".ruff_cache", ".venv", "__pycache__"]:
                    continue
                path = directory + "/" + entry.basename
                if entry.is_dir:
                    dirs.append(path)
                else:
                    files.append(path)
    if dirs:
        fail("Unexpected nesting under rules", dirs)

    # The root execroot omits rules/ entirely. Give each file an external
    # label without BUILD boundaries and stage it under its original path.
    labels = {}
    for path in sorted(files):
        name = "src/" + path + ".src"
        ctx.symlink(root.get_child(path), name)
        labels[name] = path
    ctx.file("BUILD.bazel", "exports_files(" + repr(labels.keys()) + ")")
    ctx.file("files.bzl", "RULE_FILES = " + repr({"@rule_sources//:" + k: v for k, v in labels.items()}))

rule_sources = repository_rule(implementation = _files, local = True)

def _lint_selection(ctx):
    value = ctx.getenv("AFAKT_LINT_PACKAGES", "")

    # Anything but a list that internal/lintpackages wrote checks everything.
    packages = value.removeprefix("only:").split(",") if value.startswith("only:") else ["*"]
    ctx.file("BUILD.bazel", "")
    ctx.file("packages.bzl", "LINT_PACKAGES = {}\n".format(repr(packages)))

lint_selection = repository_rule(implementation = _lint_selection)

def _stage(ctx):
    outputs = []
    workspace_configs = []
    docs_schemas = []
    for target, path in ctx.attr.srcs.items():
        out = ctx.actions.declare_file(path)
        ctx.actions.symlink(output = out, target_file = target.files.to_list()[0])
        outputs.append(out)
        if path.endswith(("/MODULE.bazel", "/.bazelrc")):
            workspace_configs.append(out)
        if path in ["rules/docs/schemas/docs.cue", "rules/docs/schemas/frontmatter.schema.json"]:
            docs_schemas.append(out)
    return [
        DefaultInfo(files = depset(outputs)),
        OutputGroupInfo(
            docs_schemas = depset(docs_schemas),
            workspace_configs = depset(workspace_configs),
        ),
    ]

stage_rules = rule(
    implementation = _stage,
    attrs = {"srcs": attr.label_keyed_string_dict(allow_files = True)},
)

def _files_ending_in(ctx):
    return DefaultInfo(files = depset([f for f in ctx.files.srcs if f.path.endswith(tuple(ctx.attr.ends))]))

# The files of `srcs` whose path ends in one of `ends`, for a test that needs only these.
files_ending_in = rule(
    implementation = _files_ending_in,
    attrs = {
        "srcs": attr.label_list(allow_files = True),
        "ends": attr.string_list(mandatory = True),
    },
)

def _vendor_manifest(ctx):
    vendor = ctx.workspace_root.get_child("vendor")
    ctx.watch_tree(vendor)

    # Git tracks a link and the executable bit too, so the manifest holds them.
    script = "\n".join([
        "cd \"$1\" || exit 1",
        "find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum || exit 1",
        "find . -type f -perm -u+x | LC_ALL=C sort | sed 's/^/exec /'",
        "find . -type l | LC_ALL=C sort | while IFS= read -r f; do",
        "  printf 'link %s -> %s\\n' \"$f\" \"$(readlink \"$f\")\"",
        "done",
    ])
    listing = ctx.execute(["sh", "-c", script, "sh", str(vendor)])
    if listing.return_code:
        fail("Hashing vendor/ failed: " + listing.stderr)
    ctx.file("manifest.txt", listing.stdout)
    ctx.file("BUILD.bazel", "exports_files([\"manifest.txt\"])\n")

# One hash for each file of vendor/, and its links and executable files, so that a test can name the whole folder as one input.
# It doesn't see a Go module that changes without a change under vendor/. go.sum pins those.
vendor_manifest = repository_rule(implementation = _vendor_manifest, local = True)
