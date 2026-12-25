"""Check curated SDK changes, extract release notes and archive published tags."""

import argparse
import datetime as dt
import json
from pathlib import Path
import re
import subprocess
import sys
from typing import NamedTuple


ROOT = Path(__file__).resolve().parents[1]
FILE = ROOT / "CHANGELOG.md"
REPO = "whalesky-labs/pdd-sdk-golang"
CATEGORIES = ("新增", "优化", "修复", "变更", "安全", "废弃", "移除")
INDEX = "已发布版本索引"
TAG = r"v[01]\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?"


class Document(NamedTuple):
    prefix: str
    pending: str
    index: str
    history: dict


class Release(NamedTuple):
    timestamp: str
    tag: str
    sha: str
    body: str


def command(*args):
    return subprocess.check_output(args, cwd=ROOT, encoding="utf-8").strip()


def entries(body):
    """Return categorized entries, rejecting empty groups and repeated summaries."""
    groups = {}
    seen = set()
    category = None
    for line in body.splitlines():
        if not line.strip():
            continue
        if line.startswith("### "):
            category = line[4:].strip()
            if category not in CATEGORIES or category in groups:
                raise ValueError(f"未知或重复的分类：{category}")
            groups[category] = []
        elif category and line.startswith("- ") and line[2:].strip():
            summary = line[2:].strip()
            if summary in seen:
                raise ValueError(f"重复条目：{summary}")
            seen.add(summary)
            groups[category].append(summary)
        else:
            raise ValueError(f"请使用三级分类标题和单行列表条目：{line}")
    for name, items in groups.items():
        if not items:
            raise ValueError(f"空分类：{name}")
    return groups


def summaries(body):
    return {item for items in entries(body).values() for item in items}


def parse(text):
    parts = re.split(r"^## (.+)$", text, flags=re.M)
    if len(parts) < 5 or parts[1] != "[Unreleased]" or parts[3] != INDEX:
        raise ValueError("请依次提供 ## [Unreleased] 和 ## 已发布版本索引")
    pending = parts[2].strip()
    history = {}
    for title, body in zip(parts[5::2], parts[6::2]):
        match = re.fullmatch(rf"\[({TAG})\] - (\d{{4}}-\d{{2}}-\d{{2}})", title)
        if not match or match[1] in history:
            raise ValueError(f"版本标题无效或重复：{title}")
        date = dt.date.fromisoformat(match[2]).isoformat()
        if not entries(body):
            raise ValueError(f"缺少版本说明：{title}")
        history[match[1]] = (date, body.strip())
    return Document(parts[0].strip(), pending, parts[4].strip(), history)


def check(text):
    _, pending, index, history = parse(text)
    changes = summaries(pending)
    for tag, (date, body) in history.items():
        if f"/releases/tag/{tag}) | {date} |" not in index:
            raise ValueError(f"请同步版本索引：{tag}")
        if changes & summaries(body):
            raise ValueError(f"未发布条目重复了 {tag} 的内容，请检查归档")
    return changes


def check_change(before, after, label):
    # The first migration starts from the old unbracketed heading.
    previous = summaries(parse(before).pending) if "## [Unreleased]" in before else set()
    if not (check(after) - previous):
        raise ValueError(f"{label} 缺少变更摘要，请在 [Unreleased] 新增或完善条目")


def previous_text(ref):
    if not command("git", "ls-tree", "--name-only", ref, "--", FILE.name):
        return ""
    return command("git", "show", f"{ref}:{FILE.name}")


def check_commits(base):
    if base == "0" * 40:
        # New branches have no previous remote tip. Review their own commits.
        base = command("git", "merge-base", "origin/main", "HEAD")
    commits = command("git", "rev-list", "--reverse", "--no-merges", f"{base}..HEAD")
    for sha in commits.splitlines():
        changed = command("git", "diff", "--name-only", f"{sha}^", sha).splitlines()
        if not changed:
            continue
        after = command("git", "show", f"{sha}:{FILE.name}")
        if changed == [FILE.name]:
            check(after)
            continue
        before = previous_text(f"{sha}^")
        check_change(before, after, sha[:12])


def releases():
    raw = command("gh", "api", "--paginate", "--slurp", f"repos/{REPO}/releases?per_page=100")
    pages = json.loads(raw)
    published = []
    for page in pages:
        for release in page:
            tag = release["tag_name"]
            if release["draft"] or not re.fullmatch(TAG, tag):
                continue
            sha = command("git", "rev-parse", f"refs/tags/{tag}^{{commit}}")
            ancestor = subprocess.run(["git", "merge-base", "--is-ancestor", sha, "HEAD"], cwd=ROOT)
            if ancestor.returncode == 1:
                continue
            ancestor.check_returncode()
            published.append(Release(release["published_at"], tag, sha, release["body"] or ""))
    return sorted(published, reverse=True)


def archive(text, published):
    prefix, pending, _, history = parse(text)
    missing = set(history) - {tag for _, tag, _, _ in published}
    if missing:
        raise ValueError(f"缺少已归档版本的发布记录：{sorted(missing)}")
    index = [f"## {INDEX}\n", "| 版本 | 发布日期（UTC） | 源码 SHA |", "| --- | --- | --- |"]
    sections = []
    consumed = set()
    url = f"https://github.com/{REPO}"
    for timestamp, tag, sha, body in published:
        date = dt.datetime.fromisoformat(timestamp.replace("Z", "+00:00")).astimezone(dt.timezone.utc).date()
        if tag in history:
            if history[tag][1] != body.strip():
                raise ValueError(f"{tag} 的历史说明与线上正文不一致")
            body = history[tag][1]
        else:
            source = command("git", "show", f"{sha}:{FILE.name}")
            if body.strip() != notes(source, tag):
                raise ValueError(f"{tag} 的 Release 正文与标签中的变更说明不一致")
            consumed.update(summaries(body))
        index.append(f"| [{tag}]({url}/releases/tag/{tag}) | {date} | [{sha[:12]}]({url}/commit/{sha}) |")
        sections.append(f"## [{tag}] - {date}\n\n{body.strip()}")
    blocks = [prefix, "## [Unreleased]"]
    for category, items in entries(pending).items():
        remaining = [f"- {item}" for item in items if item not in consumed]
        if remaining:
            blocks.extend([f"### {category}", "\n".join(remaining)])
    result = "\n\n".join([*blocks, "\n".join(index), *sections]) + "\n"
    check(result)
    return result


def notes(text, tag):
    _, pending, _, history = parse(text)
    changes = check(text)
    if tag in history:
        return history[tag][1]
    if not changes:
        raise ValueError("本次发布缺少 [Unreleased] 条目")
    return pending


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["check", "staged", "sync", "notes"])
    parser.add_argument("--base")
    parser.add_argument("--tag")
    parser.add_argument("--published", action="store_true", help="verify prior GitHub releases")
    args = parser.parse_args()
    if args.action == "staged":
        paths = command("git", "diff", "--cached", "--name-only").splitlines()
        staged = command("git", "show", f":{FILE.name}")
        if set(paths) - {FILE.name}:
            check_change(previous_text("HEAD"), staged, "暂存区")
        else:
            check(staged)
        return
    text = FILE.read_text(encoding="utf-8")
    if args.published:
        head = command("git", "rev-parse", "HEAD")
        # Rechecking a just-published commit must accept its frozen Unreleased section.
        history = parse(text).history
        previous = [r for r in releases() if r.sha != head or r.tag in history]
        if archive(text, previous) != text:
            raise ValueError("请运行 make changelog-sync 并提交归档结果")
    if args.action == "sync":
        result = archive(text, releases())
        if result != text:
            if FILE.read_text(encoding="utf-8") != text:
                raise ValueError("同步期间变更记录有更新，请重试")
            updated = FILE.with_suffix(".md.tmp")
            updated.write_text(result, encoding="utf-8")
            updated.replace(FILE)
    elif args.action == "notes":
        if not re.fullmatch(TAG, args.tag or ""):
            parser.error("notes requires --tag vX.Y.Z")
        print(notes(text, args.tag))
    else:
        check(text)
        if args.base:
            check_commits(args.base)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"CHANGELOG.md: {error}")
