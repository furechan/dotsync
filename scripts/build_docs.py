"""Build the GitHub Pages artifact from docs/ and the release installer."""

from pathlib import Path
from string import Template
import shutil

from markdown import Markdown

root = Path(__file__).resolve().parents[1]
docs = root / "docs"
site = root / "dist/pages"
repo = "https://github.com/furechan/dotsync"
layout = Template((docs / "layout.html").read_text())
site.mkdir(parents=True, exist_ok=True)

for page, title in {
    "index": "dotsync · Dotfiles for macOS and Linux",
    "design": "Design · dotsync",
    "acceptance": "Acceptance scenarios · dotsync",
}.items():
    source = (docs / f"{page}.md").read_text()
    # Keep relative Markdown links usable when browsing the repository too.
    source = source.replace("](design.md", "](design.html").replace(
        "](acceptance.md", "](acceptance.html"
    ).replace("](../", f"]({repo}/blob/main/")
    renderer = Markdown(extensions=["fenced_code", "tables", "toc"])
    body = renderer.convert(source)
    if page != "index":
        heading, content = body.split("</h1>", 1)
        body = (
            heading + "</h1>"
            + "<details><summary>On this page</summary>"
            + renderer.toc + "</details>" + content
        )
    (site / f"{page}.html").write_text(layout.substitute(title=title, body=body))

shutil.copyfile(docs / "style.css", site / "style.css")
shutil.copyfile(root / "install-release.sh", site / "install.sh")
