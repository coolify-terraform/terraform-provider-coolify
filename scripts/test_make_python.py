"""make ci must honor PYTHON= when python3 is not the interpreter name."""

from __future__ import annotations

import unittest
from pathlib import Path

MAKEFILE = Path(__file__).resolve().parents[1] / "GNUmakefile"
AGENTS = Path(__file__).resolve().parents[1] / "AGENTS.md"


class TestMakePython(unittest.TestCase):
    def test_ci_recipes_use_python_variable(self) -> None:
        text = MAKEFILE.read_text(encoding="utf-8")
        self.assertNotIn("python3 scripts/check-contract-compat.py", text)
        self.assertNotIn("python3 scripts/check-schema-contract.py", text)
        self.assertNotIn("python3 scripts/check-request-decode.py", text)
        self.assertIn("$(PYTHON) scripts/check-contract-compat.py", text)
        self.assertIn("$(PYTHON) -m venv", text)
        self.assertIn("Scripts/zizmor.exe", text)

    def test_agents_does_not_recommend_plain_tfplugindocs_install(self) -> None:
        text = AGENTS.read_text(encoding="utf-8")
        self.assertNotIn(
            "go install github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs",
            text,
        )
        self.assertIn("make tools", text)


if __name__ == "__main__":
    unittest.main()
