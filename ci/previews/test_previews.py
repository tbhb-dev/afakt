# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check that the preview workflows can touch only the two afakt preview Workers.

Each Cloudflare token reaches one script, and this is a second guard: every
Wrangler config names an allowed Worker with workers.dev off, and every wrangler
call in the preview workflows creates or deletes a pr-N Preview, never a Worker.

It also runs the build's affected step and resolve.py, to check what a push
builds and deploys (tbhb-dev/afakt#697).
"""

import datetime as dt
import importlib.util
import json
import os
import pathlib
import re
import subprocess
import tempfile
import textwrap
import types  # noqa: TC003 - a script, so nothing gains from a lazy import
import urllib.parse

import pytest

ROOT = pathlib.Path(__file__).resolve().parents[2]
PREVIEWS = ROOT / "ci" / "previews"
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
    sites: set[str] = set()
    for path in WORKFLOWS:
        text = path.read_text()
        assert "awrel" not in text, path
        for worker in re.findall(r"afakt-preview-[a-z-]+", text):
            assert worker in ALLOWED.values(), (path, worker)
        for line in re.findall(r"^\s*SITES:\s*(.+)$", text, re.MULTILINE):
            sites.update(entry.split("=")[0] for entry in line.split())
        for call in re.findall(r"wrangler\s+([^\n]+)", text):
            assert PREVIEW_CALL.match(call), (path, call)
    assert sites == set(ALLOWED)


def test_only_main_reaches_the_latest_workers() -> None:
    for site in ("docs", "storybook"):
        config = json.loads((PREVIEWS / site / "wrangler.latest.json").read_text())
        assert config["name"] == f"afakt-latest-{site}", site
        assert not {"routes", "route", "triggers"} & config.keys(), site
        text = (ROOT / ".github" / "workflows" / f"{site}-latest.yml").read_text()
        triggers = text.split("\non:\n", 1)[1].split("\npermissions:", 1)[0]
        assert triggers.split() == ["push:", "branches:", "[main]"], site
        build, deploy = text.split("\n  deploy:\n", 1)
        assert "CLOUDFLARE" not in build, site
        calls = re.findall(r"bin/wrangler\s+([^\n]+)", deploy)
        assert calls == ["deploy --config wrangler.latest.json"], site
        secrets = sorted(set(re.findall(r"secrets\.(\w+)", deploy)))
        assert secrets == [
            "CLOUDFLARE_ACCOUNT_ID",
            f"CLOUDFLARE_API_TOKEN_{site.upper()}_LATEST",
        ], site
    for path in WORKFLOWS:
        assert "latest" not in path.read_text().replace(":latest", ""), path


def workflow(name: str) -> str:
    return (ROOT / ".github" / "workflows" / f"previews-{name}.yml").read_text()


def step_script(text: str, step: str) -> str:
    """The run block of one named step."""
    body = text.split(f"- name: {step}\n", 1)[1].split("        run: |\n", 1)[1]
    return textwrap.dedent(re.split(r"\n(?= {0,8}\S)", body, maxsplit=1)[0])


def test_build_runs_at_once_without_secrets() -> None:
    text = workflow("build")
    triggers = text.split("\non:\n", 1)[1].split("\npermissions:", 1)[0]
    assert re.findall(r"^  (\w+):", triggers, re.MULTILINE) == ["push", "pull_request"]
    assert "types: [opened, reopened, synchronize]" in triggers
    assert '"!main"' in triggers
    assert "secrets." not in text
    assert ": write" not in text
    # A pull request builds its merge with main, under the name of its head.
    assert "ref:" not in text
    assert "HEAD_SHA: ${{ github.event.pull_request.head.sha || github.sha }}" in text
    # A fork's pull request never builds.
    assert "pull_request.head.repo.full_name == github.repository" in text
    for name in ("build", "deploy", "closed", "cleanup"):
        assert not re.search(r"^  pull_request_target:", workflow(name), re.MULTILINE)


def deployed(site: str, head: int, served: int | None) -> bool:
    """Run a latest deploy of one of three commits while the site serves another."""
    text = (ROOT / ".github" / "workflows" / f"{site}-latest.yml").read_text()
    with tempfile.TemporaryDirectory(dir=os.environ["TEST_TMPDIR"]) as tmp:
        origin, clone = pathlib.Path(tmp, "origin"), pathlib.Path(tmp, "clone")

        def git(folder: pathlib.Path, *args: str) -> str:
            who = ["-c", "user.name=t", "-c", "user.email=t@example.com"]
            command = ["git", *who, "-c", "commit.gpgsign=false", *args]
            done = subprocess.run(
                command, cwd=folder, check=True, capture_output=True, text=True
            )
            return done.stdout.strip()

        for folder in (origin, clone):
            folder.mkdir()
            git(folder, "init", "-q", "-b", "main")
        commits = []
        for number in range(3):
            git(origin, "commit", "-q", "--allow-empty", "-m", str(number))
            commits.append(git(origin, "rev-parse", "HEAD"))
        # actions/checkout leaves a clone like this one, with one commit.
        git(clone, "fetch", "-q", "--depth=1", origin.as_uri(), commits[head])
        git(clone, "checkout", "-q", "--detach", "FETCH_HEAD")
        git(clone, "remote", "add", "origin", origin.as_uri())
        sha, called = pathlib.Path(tmp, "sha"), pathlib.Path(tmp, "called")
        sha.write_text("" if served is None else commits[served] + "\n")
        programs = clone / "node_modules" / ".bin"
        programs.mkdir(parents=True)
        (clone / site).mkdir()
        for name, script in {
            "curl": f"cat '{sha}'",
            "wrangler": f"touch '{called}'; echo \"$HEAD_SHA\" >'{sha}'",
        }.items():
            (programs / name).write_text(f"#!/usr/bin/env bash\n{script}\n")
            (programs / name).chmod(0o755)
        subprocess.run(
            ["bash", "-e", "-c", step_script(text, "Deploy and check the address")],
            cwd=clone / site,
            check=True,
            env={
                **os.environ,
                "HEAD_SHA": commits[head],
                "PATH": f"{programs}:{os.environ['PATH']}",
            },
        )
        return called.exists()


def test_latest_deploys_unless_the_site_is_as_new() -> None:
    for site in ("docs", "storybook"):
        # main is at commit 2 throughout, so commit 1 finished after a newer merge.
        assert deployed(site, head=1, served=0), site
        assert deployed(site, head=1, served=None), site
        assert not deployed(site, head=1, served=1), site
        assert not deployed(site, head=1, served=2), site


def build_sites() -> str:
    """Return the sites and targets that the build job names."""
    return re.search(r"^      SITES: (.*)$", workflow("build"), re.MULTILINE)[1]


def affected(main_file: str, branch_file: str, event: str = "pull_request") -> str:
    """Name the sites that the affected step picks, after main has moved on."""
    with tempfile.TemporaryDirectory(dir=os.environ["TEST_TMPDIR"]) as tmp:
        repo, temp = pathlib.Path(tmp, "repo"), pathlib.Path(tmp, "temp")
        repo.mkdir()
        temp.mkdir()
        bazel = temp / "bazel"
        bazel.write_text(
            '#!/bin/sh\ncase "$*" in *//docs:dist*) echo //docs:page.md ;;'
            " *//design:storybook_dist*) echo //design:a.tsx ;; *) exit 1 ;; esac\n"
        )
        bazel.chmod(0o755)
        env = os.environ | {
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_AUTHOR_NAME": "t",
            "GIT_AUTHOR_EMAIL": "t@example.com",
            "GIT_COMMITTER_NAME": "t",
            "GIT_COMMITTER_EMAIL": "t@example.com",
            "PATH": f"{temp}:{os.environ['PATH']}",
            "RUNNER_TEMP": str(temp),
            "GITHUB_OUTPUT": str(temp / "output"),
            "EVENT": event,
            "SITES": build_sites(),
        }

        def git(*args: str) -> None:
            command = ["git", *args]
            subprocess.run(command, cwd=repo, env=env, check=True, capture_output=True)

        def commit(path: str, text: str) -> None:
            (repo / path).parent.mkdir(exist_ok=True)
            (repo / path).write_text(text)
            git("add", path)
            git("commit", "-m", path)

        git("init", "-b", "main")
        commit("docs/page.md", "start\n")
        git("branch", "work")
        commit(main_file, "main\n")
        git("update-ref", "refs/remotes/origin/main", "HEAD")
        git("switch", "work")
        commit(branch_file, "branch\n")
        if event == "pull_request":
            # The merge commit that actions/checkout takes for this event.
            git("switch", "--detach", "main")
            git("merge", "--no-ff", "work")
        script = step_script(workflow("build"), "Decide which sites the change reaches")
        command = ["bash", "-euo", "pipefail", "-c", script]
        subprocess.run(command, cwd=repo, env=env, check=True)
        output = temp / "output"
        picked = output.read_text() if output.exists() else ""
        return " ".join(re.findall(r"(\w+)=//", picked))


def test_a_push_builds_only_a_branch_that_conflicts_with_main() -> None:
    assert affected("docs/page.md", "docs/page.md", "push") == "docs"
    assert affected("other", "docs/page.md", "push") == ""


def test_a_pull_request_builds_the_sites_it_changes() -> None:
    assert affected("other", "docs/page.md") == "docs"
    assert affected("other", "design/a.tsx") == "storybook"
    assert affected("other", "pnpm-lock.yaml") == "storybook docs"
    assert affected("docs/page.md", "other") == ""
    assert affected("pnpm-lock.yaml", "other") == ""


@pytest.mark.parametrize("picked", [["docs"], ["storybook"], ["storybook", "docs"]])
def test_the_build_stages_the_picked_sites(
    tmp_path: pathlib.Path, picked: list[str]
) -> None:
    programs = tmp_path / "bin"
    programs.mkdir()
    for name, script in {
        "bazel": """echo "$*" >>calls
            case "$1 $*" in
            info*) pwd ;;
            cquery*//docs:dist) echo out/docs ;;
            cquery*) echo out/storybook ;;
            esac""",
        "node": 'echo "node $*" >>calls',
    }.items():
        (programs / name).write_text(f"#!/usr/bin/env bash\n{script}\n")
        (programs / name).chmod(0o755)
    for site in ("docs", "storybook"):
        (tmp_path / "out" / site).mkdir(parents=True)
        (tmp_path / "out" / site / "index.html").write_text(site)
    (tmp_path / "temp").mkdir()
    targets = dict(entry.split("=") for entry in build_sites().split())
    env = os.environ | {
        "PATH": f"{programs}:{os.environ['PATH']}",
        "RUNNER_TEMP": str(tmp_path / "temp"),
        "PICKED": " ".join(f"{site}={targets[site]}" for site in picked),
        "HEAD_SHA": "abc",
    }
    script = step_script(workflow("build"), "Build the sites")
    command = ["bash", "-euo", "pipefail", "-c", script]
    subprocess.run(command, cwd=tmp_path, env=env, check=True)
    staged = {path.parent.name for path in (tmp_path / "temp").glob("*/_sha")}
    assert staged == set(picked)
    for site in picked:
        assert (tmp_path / "temp" / site / "index.html").read_text() == site
    calls = (tmp_path / "calls").read_text().splitlines()
    assert ("node docs/page-dates.mjs" in calls) == ("docs" in picked)
    [build] = [call for call in calls if call.startswith("build ")]
    assert re.findall(r"//\S+", build) == [targets[site] for site in picked]


def load_script(name: str = "resolve") -> types.ModuleType:
    spec = importlib.util.spec_from_file_location(name, PREVIEWS / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


REPO = "tbhb-dev/afakt"
NOW = dt.datetime.now(dt.UTC)


class GitHub:
    """The API answers that resolve.py reads."""

    def __init__(self) -> None:
        self.pulls: list[dict] = []
        self.deployments: list[dict] = []  # Newest first, as GitHub lists them.
        self.artifacts = [{"name": "preview-docs", "expired": False}]

    def open(
        self, number: int, sha: str, repo: str = REPO, state: str = "open"
    ) -> None:
        head = {"sha": sha, "ref": "work", "repo": {"full_name": repo}}
        pull = {"number": number, "state": state, "base": {"ref": "main"}}
        self.pulls.append(pull | {"head": head})

    def record(
        self, pr: int, sha: str, state: str = "success", suffix: str = ""
    ) -> None:
        record = {"id": len(self.deployments), "sha": sha, "state": state}
        record["description"] = f"pr-{pr} preview of docs{suffix}"
        self.deployments.insert(0, record)

    def __call__(self, path: str) -> object:
        url = urllib.parse.urlsplit(path)
        query = dict(urllib.parse.parse_qsl(url.query))
        parts = url.path.removeprefix(f"repos/{REPO}/").split("/")
        if parts == ["pulls"]:
            found = [p for p in self.pulls if p["state"] == "open"]
            if "head" in query:
                head = query["head"]
                found = [p for p in found if f"tbhb-dev:{p['head']['ref']}" == head]
            return found
        if parts[0] == "pulls":
            return next(p for p in self.pulls if p["number"] == int(parts[1]))
        if parts == ["deployments"]:
            docs = query["environment"] == "preview-docs"
            found = self.deployments if docs else []
            return [d for d in found if query.get("sha", d["sha"]) == d["sha"]]
        if parts[0] == "deployments":
            number = int(parts[1])
            state = next(d["state"] for d in self.deployments if d["id"] == number)
            return [{"state": state}]
        if parts[-1] == "artifacts":
            return {"artifacts": self.artifacts}
        if parts[-1] == "runs":
            run = {"id": 7, "head_branch": "work", "created_at": NOW.isoformat()}
            return {"workflow_runs": [run | {"head_repository": {"full_name": REPO}}]}
        raise AssertionError(path)


def test_a_push_before_its_pull_request_deploys_once() -> None:
    resolve, api = load_script(), GitHub()
    previews = resolve.Previews(api, REPO)
    want = [{"pr": 5, "site": "docs", "sha": "a", "run": 7}]
    assert previews.after_build(7, "work", "a") == []
    assert previews.sweep(NOW) == []
    # The pull request opens. It may conflict with main: nothing here asks.
    api.open(5, "a")
    assert previews.sweep(NOW) == want
    assert previews.sweep(NOW + resolve.RETENTION) == []
    api.record(5, "a")
    assert previews.sweep(NOW) == []
    assert previews.after_build(7, "work", "a") == []
    # Cleanup marks it inactive on close; a reopened pull request deploys again.
    api.deployments[0]["state"] = "inactive"
    assert previews.sweep(NOW) == want
    # A force push back to an earlier commit deploys it again.
    api.deployments[0]["state"] = "success"
    api.record(5, "b")
    assert previews.sweep(NOW) == want


def test_the_schedule_does_not_retry_a_failed_deploy() -> None:
    api = GitHub()
    previews = load_script().Previews(api, REPO)
    api.open(5, "a")
    api.record(5, "a", "failure", " failed")
    assert previews.sweep(NOW) == []
    assert previews.after_build(7, "work", "a")


def test_only_an_open_pull_request_of_this_repository_deploys() -> None:
    api = GitHub()
    previews = load_script().Previews(api, REPO)
    api.open(1, "a", repo="someone/afakt")
    api.open(2, "old")
    api.open(3, "a", state="closed")
    assert previews.after_build(7, "work", "a") == []
    # The schedule takes the fork's pull request out too.
    assert [t["pr"] for t in previews.sweep(NOW)] == [2]


def test_an_artifact_cannot_name_another_pull_request() -> None:
    resolve, api = load_script(), GitHub()
    api.open(5, "a")
    api.open(6, "b")
    api.artifacts = [
        {"name": "preview-docs", "expired": False, "pr": 6},
        {"name": "preview-6", "expired": False},
    ]
    targets = resolve.Previews(api, REPO).after_build(7, "work", "a")
    assert [(t["pr"], t["sha"]) for t in targets] == [(5, "a")]
    text = workflow("deploy")
    assert "pull_requests[" not in text
    assert re.findall(r"^ +PR: (.*)$", text, re.MULTILINE) == ["${{ matrix.pr }}"]
    with tempfile.NamedTemporaryFile("r") as out:
        env = {"GITHUB_REPOSITORY": REPO, "GITHUB_OUTPUT": out.name}
        env |= {"EVENT": "workflow_run", "GITHUB_RUN_ATTEMPT": "1"}
        for pr in ("5", "6"):
            resolve.main(
                "check", env | {"PR": pr, "SITE": "docs", "HEAD_SHA": "a"}, api
            )
        assert out.read().split() == ["deploy=true", "deploy=false"]


def test_preview_comment_tracks_both_sites_and_only_edits_its_own_comment() -> None:
    comment = load_script("comment")
    root = f"repos/{REPO}"
    records = {site: [] for site in ALLOWED}
    comments = [{"id": 1, "user": {"login": "someone"}, "body": comment.MARKER}]
    statuses = {}
    files = [
        {"filename": "docs/src/content/docs/reference/index.md", "status": "modified"}
    ]

    def api(path: str, method: str = "GET", body: str = "") -> object:
        if method == "POST":
            assert path == f"{root}/issues/5/comments"
            comments.append(
                {"id": 2, "user": {"login": "github-actions[bot]"}, "body": body}
            )
        elif method == "PATCH":
            assert path == f"{root}/issues/comments/2"
            comments[1]["body"] = body
        elif "deployments?" in path:
            return records[
                path.split("environment=preview-")[1].split("&", maxsplit=1)[0]
            ]
        elif path.endswith("statuses?per_page=100"):
            return [statuses[path.split("/")[-2]]]
        elif "/files?" in path:
            return files
        else:
            assert path == f"{root}/issues/5/comments?per_page=100"
            return comments
        return None

    def record(site: str, sha: str, state: str) -> None:
        records[site].insert(
            0,
            {
                "id": sha,
                "sha": sha,
                "description": f"pr-5 preview of {site}"
                + (" failed" if state == "failure" else ""),
            },
        )
        statuses[sha] = {
            "state": state,
            "created_at": "2026-12-23T12:00:00Z",
            "log_url": "https://github.com/tbhb-dev/afakt/actions/runs/7",
        }
        comment.refresh(REPO, 5, api)

    record("storybook", "a", "success")
    record("docs", "b", "success")
    body = comments[1]["body"]
    assert "| storybook |" in body
    assert "| docs |" in body
    assert "workers.dev/reference/" in body
    assert "2026-12-23T12:00:00Z" in body
    record("docs", "c", "failure")
    assert (
        "[Failed](https://github.com/tbhb-dev/afakt/actions/runs/7) | `c`"
        in comments[1]["body"]
    )
    assert "| storybook |" in comments[1]["body"]
    statuses["a"]["state"] = statuses["c"]["state"] = "inactive"
    comment.refresh(REPO, 5, api)
    assert comments[1]["body"].count("Removed") == 2
    assert "workers.dev" not in comments[1]["body"]
    assert len(comments) == 2
    assert comments[0]["body"] == comment.MARKER


def test_changed_pages_are_safe_and_limited() -> None:
    comment = load_script("comment")
    names = [
        "../index.md",
        "x/../page.md",
        "[bad](https://bad).md",
        "x.md\n",
        "image.png",
    ]
    files = [
        {"filename": f"docs/src/content/docs/{name}", "status": "added"}
        for name in names
    ]
    files += [{"filename": "docs/src/content/docs/gone.md", "status": "removed"}]
    files += [
        {"filename": f"docs/src/content/docs/page_{i}.mdx", "status": "added"}
        for i in range(12)
    ]
    links = comment.pages(files, "https://preview.example.com")
    assert len(links) == 10
    assert links[0] == r"- [page\_0](https://preview.example.com/page_0/)"


def test_only_comment_jobs_write_pull_requests() -> None:
    for name, dependency in (("deploy", "deploy"), ("cleanup", "cleanup")):
        other, comment = workflow(name).split("\n  comment:\n")
        assert "pull-requests: write" not in other
        assert "pull-requests: write" in comment
        assert "secrets." not in comment
        assert "environment:" not in comment
        assert "ref: main" in comment
        assert f"needs: [resolve, {dependency}]" in comment
        assert "group: previews-comment-${{ matrix.number }}" in comment
        assert "cancel-in-progress: false" in comment
