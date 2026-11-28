"""Checks the links of a Hugo build of the site (issue #14).

Usage, from the repository root, with Python 3.11 or newer (`python` on
Windows, where `python3` may be the Microsoft Store alias):

    python3 website/scripts/check-links.py <build dir>

It checks, in every page of the build:
- internal links in the HTML: the page exists and so does the #anchor;
- the Markdown copies (docs/<page>.md) and llms*.txt: no "](../" left,
  and their /docs/ links resolve like the HTML ones;
- links to files of the repository on GitHub (blob/ or tree/main/...):
  git tracks that path, with the same case.

The site URL is baseURL in website/hugo.toml and the repository is the
"GitHub" item of its main menu. It prints one line per problem and exits 1
when there is any.
"""

import sys

if sys.version_info < (3, 11):
    sys.exit("check-links.py needs Python 3.11 or newer (tomllib)")

import html
import os
import posixpath
import re
import subprocess
import tomllib
from html.parser import HTMLParser
from urllib.parse import unquote, urlsplit

REPO_ROOT = os.path.normpath(os.path.join(os.path.dirname(__file__), "..", ".."))
MD_LINK_RE = re.compile(r"\]\(([^)\s]+)\)")
# Fenced blocks (``` or ~~~, maybe indented in a list) and inline code spans.
MD_CODE_RE = re.compile(r"^[ \t]*(`{3,}|~{3,}).*?^[ \t]*\1[ \t]*$|`[^`\n]*`", re.M | re.S)


def site_settings():
    with open(os.path.join(REPO_ROOT, "website", "hugo.toml"), "rb") as f:
        config = tomllib.load(f)
    base = config["baseURL"].rstrip("/")
    github = next(m["url"] for m in config["menu"]["main"] if m.get("name") == "GitHub")
    return base, github.rstrip("/") + "/"


def tracked_paths():
    """Every file git tracks and every folder above one, with their case."""
    out = subprocess.run(["git", "ls-files", "-z"], cwd=REPO_ROOT, capture_output=True, check=True).stdout
    paths = set()
    for f in out.decode("utf-8").split("\0"):
        while f:
            paths.add(f)
            f = posixpath.dirname(f)
    return paths


class PageParser(HTMLParser):
    """Collects the ids and the href/src values of the tags of one page.
    The parser reads <script> and <style> content as raw text, so code
    there adds nothing. Code blocks hold no tags because Hugo escapes them;
    raw HTML put in a <pre> through goldmark's unsafe mode would count."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.ids = set()
        self.links = []

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if value is None:
                continue
            if name == "id":
                self.ids.add(value)
            elif name in ("href", "src"):
                self.links.append(value)

    handle_startendtag = handle_starttag


class Checker:
    def __init__(self, build_dir, base, github, tracked):
        self.build_dir = build_dir
        self.base = base
        self.github = github
        self.tracked = tracked
        self.problems = []
        self.pages = {}

    def parse(self, f):
        if f not in self.pages:
            parser = PageParser()
            with open(f, encoding="utf-8") as fh:
                parser.feed(fh.read())
            self.pages[f] = parser
        return self.pages[f]

    def built_file(self, path):
        """The file a site path serves, or None."""
        f = os.path.join(self.build_dir, unquote(path).lstrip("/"))
        if os.path.isdir(f):
            f = os.path.join(f, "index.html")
        return f if os.path.isfile(f) else None

    def check_anchor(self, src, f, fragment, url):
        if unquote(fragment) not in self.parse(f).ids:
            self.problems.append(f"{src}: missing anchor {url}")

    def check_page(self, src, url):
        parts = urlsplit(url)
        target = self.built_file(parts.path)
        if target is None:
            self.problems.append(f"{src}: missing page {url}")
        elif parts.fragment and target.endswith(".html"):
            self.check_anchor(src, target, parts.fragment, url)

    def check_github(self, src, url):
        m = re.match(re.escape(self.github) + r"(?:blob|tree)/main/([^#?]+)", url)
        if m and unquote(m.group(1)).rstrip("/") not in self.tracked:
            self.problems.append(f"{src}: not in the repository {url}")

    def check_url(self, src, page_dir, url):
        if url == self.base or url.startswith(self.base + "/"):
            url = url[len(self.base):] or "/"
        if url.startswith(self.github):
            self.check_github(src, url)
        elif re.match(r"^[a-z][a-z0-9+.-]*:", url) or url.startswith("//"):
            pass  # another site, mailto:, data:
        elif url.startswith("#"):
            if url != "#":
                self.check_anchor(src, os.path.join(self.build_dir, src), url[1:], url)
        else:
            if not url.startswith("/"):
                trailing = "/" if url.endswith("/") else ""
                url = posixpath.normpath(posixpath.join(page_dir, url)) + trailing
            self.check_page(src, url)

    def run(self):
        for root, _, files in os.walk(self.build_dir):
            for name in files:
                f = os.path.join(root, name)
                src = os.path.relpath(f, self.build_dir).replace(os.sep, "/")
                if name.endswith(".html"):
                    page_dir = posixpath.dirname("/" + src)
                    for url in self.parse(f).links:
                        self.check_url(src, page_dir, url)
                elif name.endswith(".md") or (name.startswith("llms") and name.endswith(".txt")):
                    with open(f, encoding="utf-8") as fh:
                        text = MD_CODE_RE.sub("", fh.read())  # an example in code is not a link
                    if "](../" in text:
                        self.problems.append(f"{src}: relative ](../ link in a Markdown copy")
                    for url in MD_LINK_RE.findall(text):
                        if url.startswith(("/", self.base, self.github)):
                            self.check_url(src, "/", html.unescape(url))
        return sorted(set(self.problems))


def main():
    if len(sys.argv) != 2 or not os.path.isdir(sys.argv[1]):
        sys.exit("usage: python3 website/scripts/check-links.py <build dir>")
    base, github = site_settings()
    problems = Checker(sys.argv[1], base, github, tracked_paths()).run()
    for p in problems:
        print(p)
    sys.exit(1 if problems else 0)


if __name__ == "__main__":
    main()
