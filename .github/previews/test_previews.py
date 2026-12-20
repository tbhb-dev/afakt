# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check that the preview workflows can touch only the two afakt preview Workers.

Each Cloudflare token reaches one script, and this is a second guard: every
Wrangler config names an allowed Worker with workers.dev off, and every wrangler
call in the preview workflows creates or deletes a pr-N Preview, never a Worker.
"""

import json
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parents[2]
PREVIEWS = ROOT / ".github" / "previews"
WORKFLOWS = sorted((ROOT / ".github" / "workflows").glob("previews-*.yml"))
ALLOWED = {"storybook": "afakt-preview-storybook", "docs": "afakt-preview-docs"}
PREVIEW_CALL = re.compile(r'^preview (delete )?--name "pr-\$\{?PR\}?"')


def test_configs_name_only_allowed_workers() -> None:
    configs = sorted(PREVIEWS.glob("*/wrangler.json"))
    assert configs
    for path in configs:
        site = path.parent.name
        config = json.loads(path.read_text())
        assert config["name"] == ALLOWED.get(site), path
        assert config["workers_dev"] is False, path
        assert config["preview_urls"] is True, path
        assert "previews" in config, path
        assert not {"routes", "route", "triggers"} & config.keys(), path


def test_workflows_use_allowed_sites_and_preview_calls() -> None:
    assert len(WORKFLOWS) == 4
    for path in WORKFLOWS:
        text = path.read_text()
        assert "awrel" not in text, path
        for worker in re.findall(r"afakt-preview-[a-z-]+", text):
            assert worker in ALLOWED.values(), (path, worker)
        for site in re.findall(r"^\s*-?\s*site:\s*(\S+)", text, re.MULTILINE):
            assert site in ALLOWED, (path, site)
        for call in re.findall(r"wrangler\s+([^\n]+)", text):
            assert PREVIEW_CALL.match(call), (path, call)


if __name__ == "__main__":
    test_configs_name_only_allowed_workers()
    test_workflows_use_allowed_sites_and_preview_calls()
