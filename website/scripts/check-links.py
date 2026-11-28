"""Checks the links of a Hugo build of the site (issue #14).

Usage, from the repository root:

    python3 website/scripts/check-links.py <build dir>

It checks, in every page of the build:
- internal links in the HTML: the page exists and so does the #anchor;
- the Markdown copies (docs/<page>.md) and llms*.txt: no "](../" left,
  and their /docs/ links resolve like the HTML ones;
- links to files of the repository on GitHub (blob/ or tree/main/...):
  the file exists in this checkout.

The site URL is baseURL in website/hugo.toml and the repository is the
"GitHub" item of its main menu. It prints one line per problem and exits 1
when there is any.
"""

import html
import os
import re
import sys
import tomllib
from urllib.parse import unquote, urlsplit

REPO_ROOT = os.path.normpath(os.path.join(os.path.dirname(__file__), "..", ".."))

# --minify drops the quotes around attribute values where it can.
ID_RE = re.compile(r'\bid="?([^"\s>]+)"?')
HREF_RE = re.compile(r"""\b(?:href|src)=(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))""")
MD_LINK_RE = re.compile(r"\]\(([^)\s]+)\)")


def site_settings():
    with open(os.path.join(REPO_ROOT, "website", "hugo.toml"), "rb") as f:
        config = tomllib.load(f)
    base = config["baseURL"].rstrip("/")
    github = next(m["url"] for m in config["menu"]["main"] if m.get("name") == "GitHub")
    return base, github.rstrip("/") + "/"


class Checker:
    def __init__(self, build_dir, base, github):
        self.build_dir = build_dir
        self.base = base
        self.github = github
        self.problems = []
        self.ids = {}

    def built_file(self, path):
        """The file a site path serves, or None."""
        f = os.path.join(self.build_dir, unquote(path).lstrip("/"))
        if os.path.isdir(f):
            f = os.path.join(f, "index.html")
        return f if os.path.isfile(f) else None

    def ids_of(self, f):
        if f not in self.ids:
            with open(f, encoding="utf-8") as fh:
                self.ids[f] = {html.unescape(unquote(i)) for i in ID_RE.findall(fh.read())}
        return self.ids[f]

    def check_page(self, src, url):
        parts = urlsplit(url)
        target = self.built_file(parts.path)
        if target is None:
            self.problems.append(f"{src}: missing page {url}")
        elif parts.fragment and target.endswith(".html"):
            if html.unescape(unquote(parts.fragment)) not in self.ids_of(target):
                self.problems.append(f"{src}: missing anchor {url}")

    def check_github(self, src, url):
        m = re.match(re.escape(self.github) + r"(?:blob|tree)/main/([^#?]+)", url)
        if m and not os.path.exists(os.path.join(REPO_ROOT, unquote(m.group(1)))):
            self.problems.append(f"{src}: not in the repository {url}")

    def check_url(self, src, page_path, url):
        if url.startswith(self.base):
            url = url[len(self.base):] or "/"
        if url.startswith(self.github):
            self.check_github(src, url)
        elif re.match(r"^[a-z][a-z0-9+.-]*:", url) or url.startswith("//"):
            pass  # another site, mailto:, data:
        elif url.startswith("#"):
            if url != "#" and html.unescape(unquote(url[1:])) not in self.ids_of(os.path.join(self.build_dir, src)):
                self.problems.append(f"{src}: missing anchor {url}")
        else:
            if not url.startswith("/"):
                trailing = "/" if url.endswith("/") else ""
                url = os.path.normpath(os.path.join(page_path, url)).replace(os.sep, "/") + trailing
            self.check_page(src, url)

    def run(self):
        for root, _, files in os.walk(self.build_dir):
            for name in files:
                f = os.path.join(root, name)
                src = os.path.relpath(f, self.build_dir).replace(os.sep, "/")
                if name.endswith(".html"):
                    page_path = "/" + (src[: -len("index.html")] if name == "index.html" else src)
                    with open(f, encoding="utf-8") as fh:
                        for groups in HREF_RE.findall(fh.read()):
                            raw = "".join(groups)
                            if raw:
                                self.check_url(src, page_path, html.unescape(raw))
                elif name.endswith(".md") or (name.startswith("llms") and name.endswith(".txt")):
                    with open(f, encoding="utf-8") as fh:
                        text = fh.read()
                    if "](../" in text:
                        self.problems.append(f"{src}: relative ](../ link in a Markdown copy")
                    for url in MD_LINK_RE.findall(text):
                        if url.startswith(("/", self.base, self.github)):
                            self.check_url(src, "/", url)
        return sorted(set(self.problems))


def main():
    if len(sys.argv) != 2 or not os.path.isdir(sys.argv[1]):
        sys.exit("usage: python3 website/scripts/check-links.py <build dir>")
    base, github = site_settings()
    problems = Checker(sys.argv[1], base, github).run()
    for p in problems:
        print(p)
    sys.exit(1 if problems else 0)


if __name__ == "__main__":
    main()
