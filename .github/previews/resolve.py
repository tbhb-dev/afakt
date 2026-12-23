# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Decide which previews previews-deploy.yml deploys (tbhb-dev/afakt#697).

It runs from main. It reads GitHub's API alone, never an artifact's contents:
the commit comes from the build run, and the pull request from the branch and
commit of that run.

- `resolve.py targets` writes the deploy matrix. After a build (EVENT
  workflow_run) it looks at that run. On a schedule it looks at every open pull
  request, for one that opened after its push: GitHub starts no pull_request
  run while a pull request conflicts with main.
- `resolve.py check` repeats the decision for one matrix entry, inside the
  deploy's concurrency group.
"""

# previews-deploy.yml runs this file by path, so it's no package.
# ruff: noqa: INP001

import datetime as dt
import json
import os
import pathlib
import subprocess
import sys
import urllib.parse
from collections.abc import Callable, Mapping
from typing import Any

# Takes an API path and returns the parsed JSON.
Api = Callable[[str], Any]

SITES = ("storybook", "docs")
BUILD = "previews-build.yml"
# previews-build.yml keeps its artifacts this long, so an older run has none.
RETENTION = dt.timedelta(days=3)
PAGE = 100


def gh(path: str) -> Any:  # noqa: ANN401 - parsed JSON
    args = ["gh", "api", path]
    out = subprocess.run(args, check=True, capture_output=True, text=True)  # noqa: S603
    return json.loads(out.stdout)


class Previews:
    """One repository's pull requests, build runs, and preview deployments."""

    def __init__(self, api: Api, repo: str) -> None:
        self.api = api
        self.repo = repo

    def get(self, path: str) -> Any:  # noqa: ANN401 - parsed JSON
        return self.api(f"repos/{self.repo}/{path}")

    def deployable(self, pull: dict[str, Any], sha: str) -> bool:
        """An open pull request into main, from this repository, with this head."""
        return (
            pull["state"] == "open"
            and pull["base"]["ref"] == "main"
            and (pull["head"]["repo"] or {}).get("full_name") == self.repo
            and pull["head"]["sha"] == sha
        )

    def done(self, pr: int, site: str, sha: str, *, retry: bool) -> bool:
        """Whether pull request pr's Preview of site needs no deploy of sha.

        A success means it serves sha, unless a later deploy served another
        commit, as after a force push back. previews-cleanup.yml marks a closed
        pull request's deployments inactive, so a reopened one deploys again. A
        failure stops the schedule from retrying; a build run or a re-run still
        tries.
        """
        query = f"deployments?environment=preview-{site}&per_page={PAGE}"
        name = f"pr-{pr} preview of {site}"
        here = self.get(f"{query}&sha={sha}")
        served = [d for d in here if d["description"] == name]
        if served:
            newer = (d for d in self.get(query) if d["description"] == name)
            latest = next(newer, served[0])
            if latest["sha"] == sha:
                statuses = self.get(f"deployments/{latest['id']}/statuses?per_page=1")
                if statuses and statuses[0]["state"] == "success":
                    return True
        if retry:
            return False
        return any(d["description"] == f"{name} failed" for d in here)

    def entries(
        self, pr: int, sha: str, run: int, *, retry: bool
    ) -> list[dict[str, Any]]:
        """Matrix entries for the sites that a build run uploaded and still keeps."""
        kept = self.get(f"actions/runs/{run}/artifacts?per_page={PAGE}")["artifacts"]
        names = {a["name"] for a in kept if not a["expired"]}
        return [
            {"pr": pr, "site": site, "sha": sha, "run": run}
            for site in SITES
            if f"preview-{site}" in names and not self.done(pr, site, sha, retry=retry)
        ]

    def after_build(self, run: int, branch: str, sha: str) -> list[dict[str, Any]]:
        owner = self.repo.split("/", maxsplit=1)[0]
        head = urllib.parse.quote(f"{owner}:{branch}", safe="")
        for pull in self.get(f"pulls?state=open&base=main&head={head}"):
            if self.deployable(pull, sha):
                return self.entries(pull["number"], sha, run, retry=True)
        sys.stderr.write(f"::notice::no open pull request into main has head {sha}\n")
        return []

    def sweep(self, now: dt.datetime) -> list[dict[str, Any]]:
        targets: list[dict[str, Any]] = []
        page = 1
        while True:
            pulls = self.get(f"pulls?state=open&base=main&per_page={PAGE}&page={page}")
            for pull in pulls:
                targets += self.late(pull, now)
            if len(pulls) < PAGE:
                return targets
            page += 1

    def late(self, pull: dict[str, Any], now: dt.datetime) -> list[dict[str, Any]]:
        """Matrix entries from the push run of an open pull request's head."""
        sha, branch = pull["head"]["sha"], pull["head"]["ref"]
        if not self.deployable(pull, sha):
            return []
        query = f"runs?event=push&status=success&head_sha={sha}"
        for run in self.get(f"actions/workflows/{BUILD}/{query}")["workflow_runs"]:
            if (
                run["head_branch"] == branch
                and run["head_repository"]["full_name"] == self.repo
            ):
                if now - dt.datetime.fromisoformat(run["created_at"]) >= RETENTION:
                    return []
                return self.entries(pull["number"], sha, run["id"], retry=False)
        return []


def main(command: str, env: Mapping[str, str], api: Api = gh) -> None:
    previews = Previews(api, env["GITHUB_REPOSITORY"])
    if command == "targets":
        if env["EVENT"] == "workflow_run":
            run, branch, sha = int(env["RUN_ID"]), env["BRANCH"], env["SHA"]
            targets = previews.after_build(run, branch, sha)
        else:
            targets = previews.sweep(dt.datetime.now(dt.UTC))
        line = f"targets={json.dumps(targets, separators=(',', ':'))}\n"
    elif command == "check":
        pr, site, sha = int(env["PR"]), env["SITE"], env["HEAD_SHA"]
        retry = env["EVENT"] == "workflow_run" or env["GITHUB_RUN_ATTEMPT"] != "1"
        go = previews.deployable(previews.get(f"pulls/{pr}"), sha)
        go = go and not previews.done(pr, site, sha, retry=retry)
        line = f"deploy={str(go).lower()}\n"
    else:
        sys.exit(f"unknown command: {command}")
    sys.stdout.write(line)
    with pathlib.Path(env["GITHUB_OUTPUT"]).open("a") as out:
        out.write(line)


if __name__ == "__main__":
    main(sys.argv[1], os.environ)
