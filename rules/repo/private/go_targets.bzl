# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""`go_targets`: a package's Go rules and those of its subpackages, as one target.

`repo_files` declares it in every package, so a check over all the Go code of a
tree needs no list of packages. It reads the rules by kind and needs no Go
ruleset of its own.
"""

# Internal: `repo_files` declares it.
visibility("//repo/...")

# A go_binary with this tag is linted as built, under its own transition (such
# as `goos` or `pure`), instead of the library it embeds.
_BINARY_TAG = "go-lint"

# A rule with this tag stays out, and its sources go to the output group
# `unlinted`. It is for a package that the checks can't load.
_SKIP_TAG = "no-go-lint"

_KINDS = ("go_binary", "go_library", "go_test")

_GoTargetsInfo = provider(
    doc = "What a `go_targets` target and those below it gather.",
    fields = {
        "data": "depset of the files the Go rules embed and the Go files they generate.",
        "linux_srcs": "depset of the sources of the rules that only Linux builds.",
        "unlinted_srcs": "depset of the sources of the rules tagged `no-go-lint`.",
    },
)

def _impl(ctx):
    infos = [d[_GoTargetsInfo] for d in ctx.attr.deps if _GoTargetsInfo in d]
    data = depset(
        ctx.files.data + [f for f in ctx.files.srcs if not f.is_source and f.extension == "go"],
        transitive = [i.data for i in infos],
    )
    linux_srcs = depset(ctx.files.linux_srcs, transitive = [i.linux_srcs for i in infos])
    unlinted_srcs = depset(ctx.files.unlinted_srcs, transitive = [i.unlinted_srcs for i in infos])
    return [
        DefaultInfo(files = data),
        OutputGroupInfo(linux_only = linux_srcs, unlinted = unlinted_srcs),
        _GoTargetsInfo(data = data, linux_srcs = linux_srcs, unlinted_srcs = unlinted_srcs),
    ]

_go_targets = rule(
    implementation = _impl,
    doc = "Gathers Go rules. Aspects that follow `deps` reach every one of them.",
    attrs = {
        "data": attr.label_list(allow_files = True),
        # The aspects of the checks follow this attribute.
        "deps": attr.label_list(),
        "linux_srcs": attr.label_list(allow_files = True),
        "srcs": attr.label_list(allow_files = True),
        "unlinted_srcs": attr.label_list(allow_files = True),
    },
)

def _union(rules, attr):
    """A list attribute of existing rules, joined.

    Each holds a tuple or a select. A label list may not repeat a label, and
    two rules may name the same file.
    """
    plain = {}
    selects = []
    for rule in rules:
        value = rule.get(attr)
        if type(value) == "tuple":
            plain.update([(item, True) for item in value])
        elif value:
            selects.append(value)
    result = list(plain)
    for value in selects:
        result = result + value
    return result

def _linux_only(rule):
    constraints = [str(c) for c in rule.get("target_compatible_with") or []]
    if not constraints:
        return False
    if len(constraints) == 1 and constraints[0].endswith("//os:linux"):
        return True
    fail("go_targets: {} is restricted to {}; only @platforms//os:linux is supported".format(rule["name"], constraints))

def _go_targets_impl(name, visibility, subpackages):
    rules = [r for r in native.existing_rules().values() if r["kind"] in _KINDS]
    skipped = [r for r in rules if _SKIP_TAG in (r.get("tags") or [])]
    rules = [r for r in rules if r not in skipped]

    # Tests, tagged binaries and binaries with their own sources are listed as
    # themselves. A library one of them embeds is reached through it, in its
    # configuration. Only Linux builds a restricted rule, so such a rule
    # stands in for a restricted library alone.
    roots = [
        r
        for r in rules
        if r["kind"] == "go_test" or (r["kind"] == "go_binary" and (_BINARY_TAG in (r.get("tags") or []) or r.get("srcs")))
    ]
    embedded = {}
    for r in roots:
        for label in r.get("embed") or []:
            embedded.setdefault(str(label).rpartition(":")[2], []).append(_linux_only(r))
    for r in rules:
        if r["kind"] == "go_library":
            by = embedded.get(r["name"], [])
            if not by or (all(by) and not _linux_only(r)):
                roots.append(r)

    # A dependency that a platform can't build would make this target, and
    # every check above it, incompatible there.
    deps = [":" + r["name"] for r in roots if not _linux_only(r)]
    linux_deps = [":" + r["name"] for r in roots if _linux_only(r)]
    _go_targets(
        name = name,
        data = _union(rules, "embedsrcs"),
        deps = deps + subpackages + (select({
            "@platforms//os:linux": linux_deps,
            "//conditions:default": [],
        }) if linux_deps else []),
        linux_srcs = _union([r for r in rules if _linux_only(r)], "srcs"),
        srcs = _union(rules, "srcs"),
        unlinted_srcs = _union(skipped, "srcs"),
        # Wildcard builds have no use for it.
        tags = ["manual"],
        # Test libraries are among the dependencies.
        testonly = True,
        visibility = visibility,
    )

# A finalizer sees every rule of the package, wherever its BUILD file declares it.
go_targets = macro(
    implementation = _go_targets_impl,
    finalizer = True,
    attrs = {
        "subpackages": attr.string_list(
            configurable = False,
            doc = "The `go_targets` label of each direct subpackage.",
        ),
    },
)
