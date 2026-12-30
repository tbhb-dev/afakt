# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the root Renovate configuration."""

import json
import re
import tomllib
from fnmatch import fnmatchcase
from pathlib import Path

import yaml

# Match strings first, preserving comment markers and commas inside strings.
TOKENS = re.compile(r'"(?:\\.|[^"\\])*"|//[^\n]*|/\*.*?\*/', re.DOTALL)


def parse_config(source: str) -> dict:
    """Read JSON5 without changing string values."""
    source = TOKENS.sub(lambda m: m[0] if m[0].startswith('"') else "", source)
    # Transform only the gaps between strings, where keys and commas occur.
    parts = re.split(r'("(?:\\.|[^"\\])*")', source)
    for index in range(0, len(parts), 2):
        parts[index] = re.sub(r"([A-Za-z_$][\w$]*)\s*:", r'"\1":', parts[index])
        parts[index] = re.sub(r",\s*([}\]])", r"\1", parts[index])
    return json.loads("".join(parts))


CONFIG = parse_config(Path("renovate.json5").read_text())
RULES = CONFIG["packageRules"]
DAILY = ["* 0-11 * * *"]


def matches(rule: dict, update: dict) -> bool:
    """Apply the match keys the rules use; any other key fails the match."""
    for key, wanted in rule.items():
        if not key.startswith("match"):
            continue
        field = {
            "matchDepTypes": "depType",
            "matchManagers": "manager",
            "matchFileNames": "packageFile",
            "matchUpdateTypes": "updateType",
            "matchPackageNames": "packageName",
            "matchDepNames": "depName",
            "matchDatasources": "datasource",
        }.get(key)
        if field is None or field not in update:
            return False
        if not any(fnmatchcase(update[field], pattern) for pattern in wanted):
            return False
    return True


def resolve(update: dict) -> dict:
    """Merge every matching rule in order, so the last one wins."""
    resolved = {}
    for rule in RULES:
        if matches(rule, update):
            resolved.update(rule)
    return resolved


def check_allowlist(commands: list[str], patterns: list[str]) -> list[str]:
    """Return every command coverage and unused-pattern failure."""
    errors = []
    for command in commands:
        count = sum(re.fullmatch(pattern, command) is not None for pattern in patterns)
        if count != 1:
            errors.append(f"Command {command!r} matches {count} regular expressions")
    errors.extend(
        f"Regular expression {pattern!r} matches no command"
        for pattern in patterns
        if not any(re.fullmatch(pattern, command) for command in commands)
    )
    return errors


def test_automerge_only_for_approvable_updates() -> None:
    assert CONFIG["platformAutomerge"] is True
    assert CONFIG["automerge"] is False
    for kind in ("major", "minor", "patch", "pin", "pinDigest"):
        assert resolve({"updateType": kind})["automerge"] is True, kind
    for kind in ("digest", "lockFileMaintenance", "replacement", "rollback"):
        assert "automerge" not in resolve({"updateType": kind}), kind
    assert CONFIG["vulnerabilityAlerts"]["automerge"] is False
    # One rule turns it on, and nothing else does.
    assert str(CONFIG).count("'automerge': True") == 1


def test_allowlist() -> None:
    assert CONFIG["extends"] == ["config:best-practices", ":gitSignOff"]
    assert "rules/go/e2e/smoke/govulncheck/**" in CONFIG["ignorePaths"]
    tasks = [rule["postUpgradeTasks"] for rule in RULES if "postUpgradeTasks" in rule]
    assert len(tasks) == 2
    command = (
        "cd rules && bazelisk build //:preset && "
        "cp bazel-bin/_preset.bazelrc preset.bazelrc"
    )
    assert check_allowlist(tasks[0]["commands"], [re.escape(command)]) == []
    assert tasks[0]["fileFilters"] == ["rules/preset.bazelrc"]
    assert tasks[0]["executionMode"] == "branch"
    root = resolve({"manager": "gomod", "packageFile": "go.mod"})
    assert root["postUpgradeTasks"] == tasks[1]
    assert tasks[1]["commands"] == ["bash third_party/vendor.sh bazelisk"]
    assert tasks[1]["fileFilters"] == ["vendor/**"]
    assert tasks[1]["executionMode"] == "branch"
    nested = resolve({"manager": "gomod", "packageFile": "rules/go/go.mod"})
    assert "postUpgradeTasks" not in nested


def test_vendor_generation() -> None:
    """Keep Renovate's automatic vendor artifacts out of the script's output."""
    assert CONFIG["postUpdateOptions"] == ["gomodTidy", "gomodSkipVendor"]
    root = resolve({"manager": "gomod", "packageFile": "go.mod"})
    assert "postUpdateOptions" not in root
    (command,) = root["postUpgradeTasks"]["commands"]
    assert "go mod vendor" not in Path(".github/workflows/ci.yml").read_text()
    # CI runs the script through //ci/run:vendor_test, which gives it its own Bazel.
    script = command.removesuffix(" bazelisk")
    assert f"{script} " in Path("ci/run/vendor.sh").read_text()


def test_negative_fixtures() -> None:
    for commands, patterns, detail in (
        (["unsafe"], ["^allowed$"], "Command 'unsafe' matches 0"),
        (["allowed"], ["^allowed$", "^unused$"], "'matches no command'"),
        (["allowed"], ["^allowed$", "^allow.*$"], "Command 'allowed' matches 2"),
    ):
        errors = check_allowlist(commands, patterns)
        assert errors
        if "matches no command" in detail:
            assert "Regular expression '^unused$' matches no command" in errors
        else:
            assert any(detail in error for error in errors), errors


def test_json5_strings_survive() -> None:
    config = parse_config("""// comment
    {url: "https://example.test/a,]", commands: ["run //:target",],}
    """)
    assert config == {"url": "https://example.test/a,]", "commands": ["run //:target"]}


def test_groups() -> None:
    for manager in ("github-actions", "mise"):
        for kind in ("minor", "patch", "digest", "pin", "pinDigest"):
            pin = resolve({"manager": manager, "updateType": kind})
            assert pin["groupName"] == "pins"
            assert pin["schedule"] == DAILY
            assert pin["rebaseWhen"] == "behind-base-branch"
            assert "postUpgradeTasks" not in pin
    assert resolve({"manager": "mise"})["extractVersion"] == "^v?(?<version>.+)$"
    assert "extractVersion" not in resolve({"manager": "github-actions"})
    assert (
        resolve({"manager": "github-actions", "updateType": "major"})["groupName"]
        == "github-actions"
    )
    for rule in RULES:
        if rule.get("groupName") not in (None, "pins", "github-actions"):
            assert rule.get("rebaseWhen") == "conflicted", rule
        if "postUpgradeTasks" in rule:
            assert rule.get("groupName") != "pins"
    for update, group in [
        (
            {"manager": "github-actions", "datasource": "github-runners"},
            "{{{depName}}} runner",
        ),
        ({"depName": "ghcr.io/renovatebot/renovate"}, "renovate"),
        ({"manager": "mise", "packageName": "uv"}, "uv"),
        ({"manager": "bazel-module", "depType": "bazel_dep"}, "bazel modules"),
        ({"manager": "gomod", "depType": "require"}, "go deps"),
        ({"manager": "gomod", "depType": "indirect"}, "go deps"),
        ({"datasource": "golang-version"}, "go toolchain"),
        ({"manager": "pep621"}, "python deps"),
        ({"datasource": "custom.dugite"}, "git (dugite-native)"),
    ]:
        result = resolve(dict(update, updateType="minor"))
        assert result["groupName"] == group, update
        assert result["rebaseWhen"] == "conflicted"
    for name in ("bazelbuild/bazel", "bazelrc-preset.bzl"):
        result = resolve(
            {"manager": "mise", "packageName": name, "updateType": "patch"}
        )
        assert result["groupName"] == "bazel version"
        assert result["schedule"] == DAILY
        assert "postUpgradeTasks" in result
    for platform in (
        "linux_arm64",
        "linux_x86_64",
        "macos_arm64",
        "windows_x86_64",
    ):
        result = resolve(
            {"manager": "bazel", "depName": f"afakt_rules_ast_grep_{platform}"}
        )
        assert result["groupName"] == "ast-grep"


NATIVE_CHECKERS = {
    "actionlint": "rhysd/actionlint",
    "editorconfig-checker": "editorconfig-checker/editorconfig-checker",
    "rumdl": "rvben/rumdl",
    "github:owenlamont/ryl": "owenlamont/ryl",
    "shellcheck": "koalaman/shellcheck",
    "shfmt": "mvdan/sh",
    "tombi": "tombi-toml/tombi",
}
ROOT_ARCHIVES = {"ruff": "astral-sh/ruff", "prek": "j178/prek"}


def test_hook_versions() -> None:
    pins = tomllib.loads(Path("mise.toml").read_text())["tools"]
    lock = tomllib.loads(Path("mise.lock").read_text())["tools"]
    for tool in (*NATIVE_CHECKERS, *ROOT_ARCHIVES, "cspell", "buildifier"):
        assert tool in pins, f"mise.toml: {tool}"
        assert re.fullmatch(r"\d+\.\d+\.\d+", pins[tool]), f"mise.toml: {tool}"
        assert [record["version"] for record in lock.get(tool, [])] == [pins[tool]], (
            f"mise.lock: {tool}"
        )

    for source, tools, count in (
        ("rules/pins/extensions.bzl", NATIVE_CHECKERS, 4),
        ("MODULE.bazel", ROOT_ARCHIVES, 2),
    ):
        manifest = Path(source).read_text()
        for tool, upstream in tools.items():
            releases = re.findall(
                rf'https://github\.com/{upstream}/releases/download/v?([^/"\s]+)/([^"\s]+)',
                manifest,
            )
            assert [version for version, _ in releases] == [pins[tool]] * count, (
                f"{source}: {tool}"
            )
            assert len(set(releases)) == count, f"{source}: duplicate {tool} archive"

    packages = tomllib.loads(Path("rules/uv.lock").read_text())["package"]
    assert [p["version"] for p in packages if p["name"] == "ruff"] == [pins["ruff"]], (
        "rules/uv.lock: ruff"
    )
    project = tomllib.loads(Path("rules/pyproject.toml").read_text())
    requirements = project["dependency-groups"]["dev"]
    assert [r for r in requirements if re.match(r"(?i)ruff\b", str(r))] == [
        f"ruff=={pins['ruff']}"
    ], "rules/pyproject.toml: ruff"

    buildifier = re.findall(
        r'bazel_dep\(\s*name\s*=\s*"buildifier_prebuilt",\s*version\s*=\s*"([^"]*)"',
        Path("rules/MODULE.bazel").read_text(),
    )
    assert len(buildifier) == 1, "rules/MODULE.bazel: buildifier_prebuilt"
    assert re.fullmatch(rf"{re.escape(pins['buildifier'])}(?:\.\d+)?", buildifier[0]), (
        "rules/MODULE.bazel: buildifier_prebuilt"
    )

    cspell = Path("rules/lint/private/cspell")
    package = json.loads((cspell / "package.json").read_text())
    assert package["dependencies"]["cspell"] == pins["cspell"], (
        f"{cspell}/package.json: cspell"
    )
    pnpm = yaml.safe_load((cspell / "pnpm-lock.yaml").read_text())
    assert (
        pnpm["importers"]["."]["dependencies"]["cspell"]["version"] == pins["cspell"]
    ), f"{cspell}/pnpm-lock.yaml: cspell"


def test_hook_groups() -> None:
    updates = [
        ({"manager": manager, "packageName": name}, name)
        for name in (*NATIVE_CHECKERS.values(), *ROOT_ARCHIVES.values())
        for manager in ("mise", "bazel")
    ] + [
        ({"manager": "mise", "packageName": "cspell"}, "cspell"),
        (
            {"manager": "npm", "packageFile": "rules/lint/private/cspell/package.json"},
            "cspell",
        ),
        ({"manager": "mise", "depName": "buildifier"}, "buildifier"),
        (
            {
                "manager": "bazel-module",
                "depName": "buildifier_prebuilt",
                "depType": "bazel_dep",
            },
            "buildifier",
        ),
        (
            {
                "manager": "pep621",
                "packageName": "ruff",
                "packageFile": "rules/pyproject.toml",
            },
            "astral-sh/ruff",
        ),
    ]
    for update, group in updates:
        for kind in ("patch", "minor", "major"):
            result = resolve(dict(update, updateType=kind))
            assert (
                result.get("groupName", "").replace(
                    "{{{packageName}}}", update.get("packageName", "")
                )
                == group
            ), update
            assert result.get("schedule", ["at any time"]) == ["at any time"], update
            assert result.get("rebaseWhen") == "conflicted", update


def test_security_updates_skip_cooldown() -> None:
    assert resolve({"updateType": "patch"})["minimumReleaseAge"] == "5 days"
    assert CONFIG["osvVulnerabilityAlerts"]
    alerts = CONFIG["vulnerabilityAlerts"]
    assert alerts["minimumReleaseAge"] is None
    assert alerts["rebaseWhen"] == "conflicted"
    assert alerts["groupName"] == (
        "{{#if (or (equals datasource 'go') (equals datasource 'npm'))}}"
        "{{{datasource}}} security updates{{else}}{{{depName}}}{{/if}}"
    )
    assert alerts["groupSlug"] == (
        "{{#if (or (equals datasource 'go') (equals datasource 'npm'))}}"
        "{{{datasource}}}-security-updates{{else}}"
        "{{{datasource}}}-{{{depNameSanitized}}}-vulnerability{{/if}}"
    )
    for key in (
        "separateMajorMinor",
        "separateMultipleMajor",
        "separateMultipleMinor",
        "separateMinorPatch",
    ):
        assert alerts[key] is False


def test_holds() -> None:
    for name, files, limit in [
        (
            "typescript",
            ["rules/astro/package.json", "rules/typescript/package.json"],
            "<7",
        ),
        ("@storybook-astro/framework", None, "<2"),
    ]:
        (rule,) = [
            r
            for r in RULES
            if r.get("matchPackageNames") == [name] and r.get("matchFileNames") == files
        ]
        assert rule["matchManagers"] == ["npm"]
        assert rule["allowedVersions"] == limit


def test_validator_pin() -> None:
    (manager,) = [
        m
        for m in CONFIG["customManagers"]
        if "renovatebot/renovate" in m["matchStrings"][0]
    ]
    pattern = manager["matchStrings"][0].replace("(?<", "(?P<")
    (image,) = re.findall(
        pattern, Path("ci/renovate/renovate_validator_test.sh").read_text()
    )
    assert re.search("^sha256:[a-f0-9]{64}$", image[2])


WORKFLOW = Path(".github/workflows/renovate.yml").read_text()


def test_workflow_allowlist() -> None:
    """The workflow allows exactly the postUpgradeTasks commands, anchored."""
    (block,) = re.findall(
        r"RENOVATE_ALLOWED_COMMANDS: >-\n((?:\s+.*\n)+?)\s+RENOVATE_HOST_RULES",
        WORKFLOW,
    )
    patterns = json.loads(" ".join(line.strip() for line in block.splitlines()))
    commands = [
        command
        for rule in RULES
        if "postUpgradeTasks" in rule
        for command in rule["postUpgradeTasks"]["commands"]
    ]
    assert len(commands) == 2
    assert check_allowlist(commands, patterns) == []
    assert all(p.startswith("^") and p.endswith("$") for p in patterns)


def test_workflow_image_matches_validator() -> None:
    pattern = r"ghcr\.io/renovatebot/renovate:[0-9.]+@sha256:[a-f0-9]{64}"
    (image,) = re.findall(pattern, WORKFLOW)
    assert re.findall(
        pattern, Path("ci/renovate/renovate_validator_test.sh").read_text()
    ) == [image]


def test_workflow_dry_run_and_scope() -> None:
    assert "github.event_name == 'workflow_dispatch' && inputs.dry_run" in WORKFLOW
    assert re.search(r"dry_run:\n(?:\s+.*\n)*?\s+default: true", WORKFLOW)
    assert "RENOVATE_REPOSITORIES: ${{ github.repository }}" in WORKFLOW
    assert "uses: tbhb-dev/" not in WORKFLOW


AWREL_MANAGER = next(
    manager
    for manager in CONFIG["customManagers"]
    if manager.get("depNameTemplate") == "tbhb-dev/awrel"
)
# Python spells the named capture differently from Renovate's RE2.
AWREL_PATTERN = re.compile(AWREL_MANAGER["matchStrings"][0].replace("(?<", "(?P<"))


def test_manager() -> None:
    assert AWREL_MANAGER["customType"] == "regex"
    assert AWREL_MANAGER["datasourceTemplate"] == "github-tags"
    files = AWREL_MANAGER["managerFilePatterns"][0][1:-1]
    for name in (".mcp.json", "tools/.mcp.json"):
        assert re.search(files, name) is not None
    for name in ("mcp.json", ".mcp.json5", "other.json"):
        assert re.search(files, name) is None


def test_json_arguments() -> None:
    for source in (
        '"args": ["run", "go.tbhb.dev/awrel/cmd/awrel@v0.5.0", "mcp"],',
        '"args": [\n  "run",\n  "go.tbhb.dev/awrel/cmd/awrel@v0.5.0",\n  "mcp"\n],',
    ):
        matches = list(AWREL_PATTERN.finditer(source))
        assert [match["currentValue"] for match in matches] == ["v0.5.0"]


def test_unrelated_and_comment_lines() -> None:
    for source in (
        '"args": ["run", "example.com/other/cmd/other@v0.5.0", "mcp"],',
        "# go run go.tbhb.dev/awrel/cmd/awrel@v0.5.0 mcp",
    ):
        assert AWREL_PATTERN.search(source) is None


VM_PINS = "internal/adapter/outbound/vmimage/images.txt"
VM_NAMES = [f"ghcr.io/tbhb-dev/afakt-vm-base-{arch}" for arch in ("amd64", "arm64")]


def test_vm_images_match() -> None:
    """The manager reads and writes the version and both pins of the real file."""
    (manager,) = [
        m for m in CONFIG["customManagers"] if m.get("depNameTemplate") == VM_NAMES[0]
    ]
    assert re.search(manager["managerFilePatterns"][0][1:-1], VM_PINS)
    pattern = manager["matchStrings"][0].replace("(?<", "(?P<")
    source = Path(VM_PINS).read_text()
    lines = source.splitlines()
    (header,) = [line for line in lines if line.startswith("# version: ")]
    pins = [line for line in lines if line and not line.startswith("#")]
    version = header.removeprefix("# version: ")
    digests = [pin.partition("@")[2] for pin in pins]
    assert pins == [f"{n}@{d}" for n, d in zip(VM_NAMES, digests, strict=True)]
    (match,) = re.finditer(pattern, source)
    assert match[0] == "\n".join([header, *pins])
    assert match["currentValue"] == version
    assert [match["amd64Name"], match["arm64Name"]] == VM_NAMES
    assert [match["amd64Digest"], match["arm64Digest"]] == digests

    new = ["v0.2.0-dev.9999_abcdef0", "sha256:" + "a" * 64, "sha256:" + "b" * 64]
    rendered = manager["autoReplaceStringTemplate"]
    for field, value in zip(
        ["newValue", "env.VM_IMAGE_AMD64_DIGEST", "env.VM_IMAGE_ARM64_DIGEST"],
        new,
        strict=True,
    ):
        rendered = rendered.replace("{{{" + field + "}}}", value)
    updated = source[: match.start()] + rendered + source[match.end() :]
    expected = source
    for old, value in zip([version, *digests], new, strict=True):
        expected = expected.replace(old, value)
    assert updated == expected
    (again,) = re.finditer(pattern, updated)
    assert again.group("currentValue", "amd64Digest", "arm64Digest") == tuple(new)


def test_vm_images_ignore_next_tags() -> None:
    """Renovate never matches or accepts a next-VERSION tag."""
    (manager,) = [
        m for m in CONFIG["customManagers"] if m.get("depNameTemplate") == VM_NAMES[0]
    ]
    pattern = manager["matchStrings"][0].replace("(?<", "(?P<")
    versioning = (
        manager["versioningTemplate"].removeprefix("regex:").replace("(?<", "(?P<")
    )
    next_version = "next-v0.2.0-dev.9999_abcdef0"
    block = "\n".join(
        [
            f"# version: {next_version}",
            f"{VM_NAMES[0]}@sha256:{'a' * 64}",
            f"{VM_NAMES[1]}@sha256:{'b' * 64}",
        ]
    )
    assert re.search(pattern, block) is None
    assert re.fullmatch(versioning, next_version) is None


def test_vm_images_wait_for_a_person() -> None:
    update = {
        "manager": "custom.regex",
        "packageFile": VM_PINS,
        "datasource": "docker",
        "depName": VM_NAMES[0],
        "packageName": VM_NAMES[0],
    }
    names = ["VERSION", "AMD64_DIGEST", "ARM64_DIGEST"]
    for kind in ("major", "minor", "patch"):
        result = resolve(dict(update, updateType=kind))
        assert result["groupName"] == "VM images"
        assert result["automerge"] is False
        assert result["minimumReleaseAge"] is None
        assert result["schedule"] == DAILY
        assert result["separateMajorMinor"] is False
        assert result["pinDigests"] is False
        for name in names:
            assert f"env.VM_IMAGE_{name}" in result["allowedVersions"]
    assert resolve(dict(update, updateType="digest"))["enabled"] is False

    jobs = yaml.safe_load(WORKFLOW)["jobs"]
    select = jobs["vm-images"]
    assert select["permissions"] == {"contents": "read", "packages": "read"}
    assert select["outputs"] == {
        name.lower(): f"${{{{ steps.select.outputs.{name.lower()} }}}}"
        for name in names
    }
    renovate = jobs["renovate"]
    assert renovate["needs"] == "vm-images"
    assert renovate["if"] == "${{ !cancelled() }}"
    (step,) = [s for s in renovate["steps"] if s.get("id") == "renovate"]
    assert json.loads(step["env"]["RENOVATE_CUSTOM_ENV_VARIABLES"]) == {
        f"VM_IMAGE_{name}": f"${{{{ needs.vm-images.outputs.{name.lower()} }}}}"
        for name in names
    }
    assert step["env"]["RENOVATE_PRUNE_STALE_BRANCHES"] == (
        "${{ needs.vm-images.result != 'success' && 'false' || '' }}"
    )
