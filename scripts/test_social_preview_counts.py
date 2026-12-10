"""The social card counts constructors, not files that contain one."""

from __future__ import annotations

import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SERVICE = ROOT / "internal" / "service"
SVG = ROOT / "assets" / "social-preview.svg"
WORKFLOW = ROOT / ".github" / "workflows" / "update-social-preview.yml"

_RESOURCE = re.compile(r"^func New\w*Resource\(\)", re.M)
_DATASOURCE = re.compile(r"^func New\w*DataSource\(\)", re.M)


def constructor_counts() -> tuple[int, int]:
    resources = 0
    datasources = 0
    for path in SERVICE.rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        text = path.read_text(encoding="utf-8")
        if "data_source" not in path.name:
            resources += len(_RESOURCE.findall(text))
        datasources += len(_DATASOURCE.findall(text))
    return resources, datasources


class TestSocialPreviewCounts(unittest.TestCase):
    def test_svg_matches_constructors(self) -> None:
        resources, datasources = constructor_counts()
        svg = SVG.read_text(encoding="utf-8")
        self.assertIn(f">{resources} Resources<", svg)
        self.assertIn(f">{datasources} Data Sources<", svg)

    def test_workflow_counts_lines_not_files(self) -> None:
        text = WORKFLOW.read_text(encoding="utf-8")
        self.assertNotIn("grep -rl 'func New", text)
        self.assertNotIn("| wc -l", text)
        self.assertIn("^func New[[:alnum:]]*Resource\\(\\)", text)
        self.assertIn("^func New[[:alnum:]]*DataSource\\(\\)", text)


if __name__ == "__main__":
    unittest.main()
