"""Validate the assembled static site: local links resolve, ids are unique,
images have alt text and each page declares a language and a title.

Usage: python3 scripts/check_site.py <site_dir>
"""

from __future__ import annotations

import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlparse


class Page(HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.refs: list[str] = []
        self.ids: list[str] = []
        self.problems: list[str] = []
        self.lang = False
        self.title = False
        self._in_title = False

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        a = {k: v or "" for k, v in attrs}
        if tag == "html" and a.get("lang"):
            self.lang = True
        if tag == "title":
            self._in_title = True
        if "id" in a:
            self.ids.append(a["id"])
        if tag == "img" and not a.get("alt"):
            self.problems.append(f"img without alt: {a.get('src')}")
        for key in ("href", "src"):
            if key in a:
                self.refs.append(a[key])

    def handle_data(self, data: str) -> None:
        if self._in_title and data.strip():
            self.title = True

    def handle_endtag(self, tag: str) -> None:
        if tag == "title":
            self._in_title = False


def check(site: Path) -> list[str]:
    problems: list[str] = []
    for page in sorted(site.rglob("*.html")):
        rel = page.relative_to(site)
        p = Page()
        p.feed(page.read_text(encoding="utf-8"))
        if not p.lang:
            problems.append(f"{rel}: missing <html lang>")
        if not p.title:
            problems.append(f"{rel}: missing <title>")
        if len(p.ids) != len(set(p.ids)):
            problems.append(f"{rel}: duplicate ids")
        problems += [f"{rel}: {x}" for x in p.problems]
        for ref in p.refs:
            u = urlparse(ref)
            if u.scheme or ref.startswith("#") or ref.startswith("/"):
                continue
            target = (page.parent / u.path)
            if target.is_dir():
                target = target / "index.html"
            if not target.exists():
                problems.append(f"{rel}: broken reference {ref}")
    return problems


def main() -> int:
    site = Path(sys.argv[1])
    problems = check(site)
    for problem in problems:
        print(f"site: {problem}", file=sys.stderr)
    if problems:
        return 1
    print("Site is consistent.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
