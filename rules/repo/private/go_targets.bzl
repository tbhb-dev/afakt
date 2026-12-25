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

# The systems that a rule can be restricted to.
_SYSTEMS = ("linux", "macos", "windows")

_KINDS = ("go_binary", "go_library", "go_test")

_GoTargetsInfo = provider(
    doc = "What a `go_targets` target and those below it gather.",
    fields = {
        "data": "depset of the files the Go rules embed and the Go files they generate.",
        "go_srcs": "depset of the Go files in the source tree that any of the Go rules lists.",
        "linux_srcs": "depset of the sources of the rules that only Linux builds.",
        "macos_srcs": "depset of the sources of the rules that only macOS builds.",
        "windows_srcs": "depset of the sources of the rules that only Windows builds.",
        "unlinted_srcs": "depset of the sources of the rules tagged `no-go-lint`.",
    },
)

def _impl(ctx):
    infos = [d[_GoTargetsInfo] for d in ctx.attr.deps if _GoTargetsInfo in d]
    data = depset(
        ctx.files.data + [f for f in ctx.files.srcs if not f.is_source and f.extension == "go"],
        transitive = [i.data for i in infos],
    )
    go_srcs = depset(
        [f for f in ctx.files.srcs + ctx.files.unlinted_srcs if f.is_source and f.extension == "go"],
        transitive = [i.go_srcs for i in infos],
    )
    linux_srcs = depset(ctx.files.linux_srcs, transitive = [i.linux_srcs for i in infos])
    macos_srcs = depset(ctx.files.macos_srcs, transitive = [i.macos_srcs for i in infos])
    windows_srcs = depset(ctx.files.windows_srcs, transitive = [i.windows_srcs for i in infos])
    unlinted_srcs = depset(ctx.files.unlinted_srcs, transitive = [i.unlinted_srcs for i in infos])
    return [
        DefaultInfo(files = data),
        OutputGroupInfo(go_srcs = go_srcs, linux_only = linux_srcs, macos_only = macos_srcs, unlinted = unlinted_srcs, windows_only = windows_srcs),
        _GoTargetsInfo(data = data, go_srcs = go_srcs, linux_srcs = linux_srcs, macos_srcs = macos_srcs, unlinted_srcs = unlinted_srcs, windows_srcs = windows_srcs),
    ]

_go_targets = rule(
    implementation = _impl,
    doc = "Gathers Go rules. Aspects that follow `deps` reach every one of them.",
    attrs = {
        "data": attr.label_list(allow_files = True),
        # The aspects of the checks follow this attribute.
        "deps": attr.label_list(),
        "linux_srcs": attr.label_list(allow_files = True),
        "macos_srcs": attr.label_list(allow_files = True),
        "srcs": attr.label_list(allow_files = True),
        "unlinted_srcs": attr.label_list(allow_files = True),
        "windows_srcs": attr.label_list(allow_files = True),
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

def _only_on(rule):
    """The one system that builds a restricted rule, or None for any other."""
    constraints = [str(c) for c in rule.get("target_compatible_with") or []]
    if not constraints:
        return None
    for system in _SYSTEMS:
        if len(constraints) == 1 and constraints[0].endswith("//os:" + system):
            return system
    fail("go_targets: {} is restricted to {}; only @platforms//os:linux, @platforms//os:macos or @platforms//os:windows is supported".format(rule["name"], constraints))

def _go_targets_impl(name, visibility, subpackages):
    rules = [r for r in native.existing_rules().values() if r["kind"] in _KINDS]
    skipped = [r for r in rules if _SKIP_TAG in (r.get("tags") or [])]
    rules = [r for r in rules if r not in skipped]

    # Tests, tagged binaries and binaries with their own sources are listed as
    # themselves. A library one of them embeds is reached through it, in its
    # configuration. Only one system builds a restricted rule, so such a rule
    # stands in for a library with the same restriction alone.
    roots = [
        r
        for r in rules
        if r["kind"] == "go_test" or (r["kind"] == "go_binary" and (_BINARY_TAG in (r.get("tags") or []) or r.get("srcs")))
    ]
    embedded = {}
    for r in roots:
        for label in r.get("embed") or []:
            embedded.setdefault(str(label).rpartition(":")[2], []).append(_only_on(r))
    for r in rules:
        if r["kind"] == "go_library":
            by = embedded.get(r["name"], [])
            if not by or (all(by) and not _only_on(r)):
                roots.append(r)

    # A dependency that a platform can't build would make this target, and
    # every check above it, incompatible there.
    deps = [":" + r["name"] for r in roots if not _only_on(r)] + subpackages
    only = {}
    for system in _SYSTEMS:
        restricted = [":" + r["name"] for r in roots if _only_on(r) == system]
        if restricted:
            deps = deps + select({
                "@platforms//os:" + system: restricted,
                "//conditions:default": [],
            })
        only[system] = _union([r for r in rules if _only_on(r) == system], "srcs")
    _go_targets(
        name = name,
        data = _union(rules, "embedsrcs"),
        deps = deps,
        linux_srcs = only["linux"],
        macos_srcs = only["macos"],
        srcs = _union(rules, "srcs"),
        unlinted_srcs = _union(skipped, "srcs"),
        windows_srcs = only["windows"],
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
