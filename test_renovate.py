# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the root Renovate configuration."""

import json
import re
from fnmatch import fnmatchcase
from pathlib import Path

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
DAILY = ["* 5-7 * * *"]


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


def test_automerge_disabled() -> None:
    assert CONFIG["platformAutomerge"] is False

    def check(value: object, path: str) -> None:
        if isinstance(value, dict):
            assert value.get("automerge", False) is False, path
            for key, child in value.items():
                check(child, f"{path}.{key}")
        elif isinstance(value, list):
            for index, child in enumerate(value):
                check(child, f"{path}[{index}]")

    check(CONFIG, "root")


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
    ci = Path(".github/workflows/ci.yml").read_text()
    assert "go mod vendor" not in ci
    commands = {line.strip() for line in ci.splitlines()}
    assert command.removesuffix(" bazelisk") in commands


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
    for name, limit in [("typescript", "<7"), ("@storybook-astro/framework", "<2")]:
        (rule,) = [r for r in RULES if r.get("matchPackageNames") == [name]]
        assert rule["matchManagers"] == ["npm"]
        assert rule["allowedVersions"] == limit
        if name == "typescript":
            assert rule["matchFileNames"] == [
                "rules/astro/package.json",
                "rules/typescript/package.json",
            ]


def test_validator_pin() -> None:
    (manager,) = [
        m for m in CONFIG["customManagers"] if m["datasourceTemplate"] == "docker"
    ]
    pattern = manager["matchStrings"][0].replace("(?<", "(?P<")
    (image,) = re.findall(pattern, Path("renovate_validator_test.sh").read_text())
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
    assert re.findall(pattern, Path("renovate_validator_test.sh").read_text()) == [
        image
    ]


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
