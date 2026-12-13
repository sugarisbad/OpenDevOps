"""Verify local Markdown links and coverage of both knowledge-base indexes."""

import re
import subprocess
from pathlib import Path
from urllib.parse import unquote, urlsplit


root = Path(__file__).resolve().parents[1]
files = subprocess.check_output(["git", "ls-files", "-z", "*.md"], cwd=root).decode().split("\0")
pages = {root / name: (root / name).read_text(encoding="utf-8") for name in files if name}
links = {}
headings = {}
errors = []
count = 0
for page, text in pages.items():
    body = re.sub(r"^```.*?^```[ \t]*$", "", text, flags=re.M | re.S)
    headings[page] = set()
    for title in re.findall(r"^#+ (.+)$", body, flags=re.M):
        slug = re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-")
        headings[page].add(slug)
    links[page] = set()
    for url in re.findall(r"\]\(([^)\s]+)\)", body):
        parsed = urlsplit(url)
        if parsed.scheme or parsed.netloc:
            continue
        target = (page.parent / unquote(parsed.path)).resolve() if parsed.path else page
        links[page].add((target, unquote(parsed.fragment)))
        count += 1

for page, targets in links.items():
    for target, fragment in targets:
        if not target.exists() or (fragment and fragment not in headings.get(target, set())):
            errors.append(f"{page.relative_to(root)}: broken link to {target}#{fragment}")

for lang in ("", ".ru"):
    index = root / "docs" / f"README{lang}.md"
    for page in pages.keys() - {index} - {target for target, _ in links[index]}:
        errors.append(f"{index.name}: missing {page.relative_to(root)}")

if errors:
    raise SystemExit("\n".join(sorted(errors)))
print(f"Verified {count} local links across {len(pages)} Markdown files and both indexes.")
