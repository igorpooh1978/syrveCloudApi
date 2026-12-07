"""Read and validate the changelog section for one SDK release tag."""

import argparse
from pathlib import Path
import re
import sys

CHANGELOG = Path(__file__).resolve().parents[1] / "CHANGELOG.md"
SECTIONS = ("Добавлено", "Изменено", "Устарело", "Удалено")


def release_notes(tag, changelog):
    if not re.fullmatch(r"v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?", tag):
        raise ValueError(f"{tag!r} is not a version tag")
    versions = re.split(r"^## (v[^\s]+)[ \t]*$", changelog, flags=re.M)
    entries = [entry.strip() for version, entry in zip(versions[1::2], versions[2::2]) if version == tag]
    if len(entries) != 1:
        raise ValueError(f"CHANGELOG.md must contain one section for {tag}")
    release = entries[0]
    sections = re.split(r"^### ([^\r\n]+)$", release, flags=re.M)
    if tuple(sections[1::2]) != SECTIONS or any(not item.strip() for item in sections[2::2]):
        raise ValueError(f"{tag} must include nonempty sections: {', '.join(SECTIONS)}")
    return f"## {tag}\n\n{release}\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    args = parser.parse_args()
    try:
        # Keep release Markdown UTF-8 even when stdout is a redirected Windows stream.
        sys.stdout.buffer.write(release_notes(args.tag, CHANGELOG.read_text(encoding="utf-8-sig")).encode("utf-8"))
    except (OSError, ValueError) as err:
        print(f"release notes: {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
