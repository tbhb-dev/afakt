# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Find permissions in .go-arch-lint.yml that no Go file uses.

go-arch-lint reports an import that a component may not have, but not a permission
that nobody needs anymore. Without any permissions it reports every import, and so
tells which permissions the code does need.
"""

import json
import shutil
import subprocess
from pathlib import Path

import pytest
import yaml

CONFIG = ".go-arch-lint.yml"
SOURCES = ("api", "cmd", "internal", "pdk", "sdk", "test")
MOST_WARNINGS = "32768"  # The tool accepts no more.


def _run(project: Path, *args: str) -> dict:
    result = subprocess.run(
        ["go-arch-lint", *args, "--json", "--project-path", project],
        capture_output=True,
        check=False,  # It fails when it reports an import, which is the point here.
        text=True,
    )
    assert result.stdout.startswith("{"), result.stderr
    return json.loads(result.stdout)["Payload"]


def _covers(pattern: str, package: str) -> bool:
    folder = pattern.removesuffix("/**")
    return package == folder or (folder != pattern and package.startswith(f"{folder}/"))


def _in(entry: dict) -> list[str]:
    return [entry["in"]] if isinstance(entry["in"], str) else entry["in"]


def _unused(project: Path) -> list[str]:
    config = yaml.safe_load((project / CONFIG).read_text())
    vendors = {name: _in(vendor) for name, vendor in config["vendors"].items()}
    # go-arch-lint mapping skips excluded folders, though check still reports
    # imports of them by component.
    folders = {
        folder: name
        for name, component in config["components"].items()
        for folder in _in(component)
    } | {
        str(Path(file["FileName"]).parent.relative_to(project)): file["ComponentName"]
        for file in _run(project, "mapping")["MappingList"]
    }
    (project / "none.yml").write_text(yaml.safe_dump(config | {"deps": {}}))
    report = _run(
        project, "check", "--arch-file=none.yml", f"--max-warnings={MOST_WARNINGS}"
    )
    assert report["OmittedCount"] == 0, "the tool left imports out of its report"

    used = set()
    for warning in report["ArchWarningsDeps"]:
        component, package = warning["ComponentName"], warning["ResolvedImportName"]
        own = package.removeprefix(f"{report['ModuleName']}/")
        used.add((component, "mayDependOn", folders.get(own)))
        used.update(
            (component, "canUse", name)
            for name, patterns in vendors.items()
            if any(_covers(pattern, package) for pattern in patterns)
        )
    # A package's external test imports the package, and a permission for that lets
    # nothing else in.
    return [
        f"No file of {component} imports {name}. Take {name} out of its {kind} list "
        f"in {CONFIG}, so that the next import of it needs a decision."
        for component, lists in config["deps"].items()
        for kind in ("mayDependOn", "canUse")
        for name in lists.get(kind, [])
        if name != component and (component, kind, name) not in used
    ]


def test_every_permission_has_an_import(tmp_path: Path) -> None:
    """Some file needs each permission, on whatever system it builds."""
    for folder in SOURCES:
        shutil.copytree(folder, tmp_path / folder)
    for file in ("go.mod", CONFIG):
        shutil.copy(file, tmp_path)
    unused = _unused(tmp_path.resolve())
    assert not unused, "\n".join(unused)


@pytest.mark.parametrize(
    ("lists", "unused"),
    [
        ({"mayDependOn": ["store"], "canUse": ["uuid", "yaml"]}, []),
        ({"mayDependOn": ["app", "store"], "canUse": ["uuid", "yaml"]}, []),
        ({"mayDependOn": ["store", "old"], "canUse": ["uuid", "yaml"]}, ["old"]),
        ({"mayDependOn": ["store"], "canUse": ["uuid", "yaml", "sql"]}, ["sql"]),
        ({"mayDependOn": ["store", "plat_health"], "canUse": ["uuid", "yaml"]}, []),
        (
            {
                "mayDependOn": ["store", "plat_health", "plat_old"],
                "canUse": ["uuid", "yaml"],
            },
            ["plat_old"],
        ),
    ],
)
def test_finds_unused_permissions(
    tmp_path: Path, lists: dict[str, list[str]], unused: list[str]
) -> None:
    """It names unused permissions across excluded, test, and one-system files."""
    files = {
        "go.mod": "module example.com/m\n",
        "app/app_windows.go": (
            'package app\n\nimport (\n\t_ "example.com/m/plat/health"\n'
            '\t_ "example.com/m/store"\n)\n'
        ),
        "app/app_test.go": (
            'package app\n\nimport (\n\t_ "example.com/uuid"\n'
            '\t_ "example.com/yaml/v3/node"\n)\n'
        ),
        "store/store.go": "package store\n",
        "old/old.go": "package old\n",
        "plat/health/health.go": "package health\n",
        "plat/old/old.go": "package old\n",
        CONFIG: yaml.safe_dump(
            {
                "version": 3,
                "allow": {"depOnAnyVendor": False, "deepScan": False},
                "exclude": ["plat"],
                "components": {
                    "app": {"in": "app"},
                    "store": {"in": "store"},
                    "old": {"in": "old"},
                    "plat_health": {"in": "plat/health"},
                    "plat_old": {"in": "plat/old"},
                },
                "vendors": {
                    "uuid": {"in": "example.com/uuid"},
                    "yaml": {"in": ["example.com/yaml/**"]},
                    "sql": {"in": "example.com/sql"},
                },
                "deps": {"app": lists},
            }
        ),
    }
    for name, text in files.items():
        (tmp_path / name).parent.mkdir(parents=True, exist_ok=True)
        (tmp_path / name).write_text(text)
    found = _unused(tmp_path.resolve())
    assert [line.split(".")[0] for line in found] == [
        f"No file of app imports {name}" for name in unused
    ]
