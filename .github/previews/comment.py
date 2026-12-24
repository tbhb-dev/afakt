# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Refresh the preview comment from both sites' deployment records."""

# ruff: noqa: INP001

import json
import os
import re
import subprocess
import sys
from typing import Any

MARKER = "<!-- afakt-preview-links -->"
PAGE_PATH = re.compile(
    r"docs/src/content/docs/((?:[a-z0-9][a-z0-9._-]*/)*[a-z0-9][a-z0-9._-]*)\.mdx?"
)


def gh(path: str, method: str = "GET", body: str = "") -> Any:  # noqa: ANN401
    args = ["gh", "api", path, "-X", method]
    if method == "GET":
        args += ["--paginate", "--slurp"]
    else:
        args += ["-f", f"body={body}"]
    out = subprocess.run(args, check=True, capture_output=True, text=True)  # noqa: S603
    result = json.loads(out.stdout)
    return [item for page in result for item in page] if method == "GET" else result


def pages(files: list[dict], url: str) -> list[str]:
    links = []
    for file in files:
        match = PAGE_PATH.fullmatch(file["filename"])
        if not match or file["status"] == "removed":
            continue
        name = match[1]
        route = re.sub(r"(^|/)index$", "", name).rstrip("/")
        label = re.sub(r"([._-])", r"\\\1", name)
        links.append(f"- [{label}]({url}/{route + '/' if route else ''})")
    return links[:10]


def refresh(repo: str, pr: int, api: Any = gh) -> None:  # noqa: ANN401
    root = f"repos/{repo}"
    rows = []
    changed = []
    for site in ("docs", "storybook"):
        name = f"pr-{pr} preview of {site}"
        deployments = api(f"{root}/deployments?environment=preview-{site}&per_page=100")
        for deployment in deployments:
            if deployment["description"] not in (name, f"{name} failed"):
                continue
            statuses = api(
                f"{root}/deployments/{deployment['id']}/statuses?per_page=100"
            )
            if statuses:
                break
        else:
            continue
        status = statuses[0]
        url = f"https://pr-{pr}-afakt-preview-{site}.tbhb.workers.dev"
        state = status["state"]
        link = "Removed"
        if state == "success":
            link = f"[Open preview]({url})"
            if site == "docs":
                changed = pages(api(f"{root}/pulls/{pr}/files?per_page=100"), url)
        elif state != "inactive":
            link = f"[Failed]({status['log_url']})"
        sha = deployment["sha"]
        rows.append(f"| {site} | {link} | `{sha[:12]}` | {status['created_at']} |")
    if not rows:
        return
    lines = [
        MARKER,
        "",
        "| Site | Preview | Commit | Time (UTC) |",
        "| --- | --- | --- | --- |",
        *rows,
    ]
    if changed:
        lines += ["", "Changed docs pages", "", *changed]
    publish(api, root, pr, "\n".join(lines))


def publish(api: Any, root: str, pr: int, body: str) -> None:  # noqa: ANN401
    for comment in api(f"{root}/issues/{pr}/comments?per_page=100"):
        if comment["user"]["login"] == "github-actions[bot]" and comment[
            "body"
        ].startswith(MARKER):
            if comment["body"] != body:
                api(f"{root}/issues/comments/{comment['id']}", "PATCH", body)
            return
    api(f"{root}/issues/{pr}/comments", "POST", body)


if __name__ == "__main__":
    refresh(os.environ["GITHUB_REPOSITORY"], int(sys.argv[1]))
