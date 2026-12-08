from __future__ import annotations

from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest
from urllib.parse import unquote, urlsplit


ROOT = Path(__file__).resolve().parents[1]
SKILL_DIR = ROOT / "moi-cli"
PUBLIC_REFERENCE_DIRECTORIES = {"contracts", "domains", "recipes"}
LINK = re.compile(r"(?<!!)\[[^\]\n]+\]\(([^\s)]+)\)")
FENCE = re.compile(r"^```(?:[\w-]+)?\s*$", re.MULTILINE)
SHELL_BLOCK = re.compile(r"^```(?:bash|sh)\n(.*?)^```", re.MULTILINE | re.DOTALL)
INTERNAL_REFERENCE = re.compile(
    r"references/iterations/|capability-cards\.json|/Users/|"
    r"moi\.matrixorigin\.cn/newmoi|sk-uca-v\d+-[A-Za-z0-9_-]{12,}"
)
ANCHOR = re.compile(r"^#{1,6}\s+(.+)$", re.MULTILINE)


def heading_id(heading: str) -> str:
    heading = re.sub(r"[^\w\-\s]", "", heading.lower())
    return heading.strip().replace(" ", "-")


class CodexSkillTests(unittest.TestCase):
    def assert_markdown_works(self, document: Path, root: Path) -> None:
        text = document.read_text()
        self.assertEqual(len(FENCE.findall(text)) % 2, 0, document)
        for target in LINK.findall(text):
            parsed = urlsplit(target)
            if parsed.scheme or parsed.netloc:
                continue
            resolved = (document.parent / unquote(parsed.path)).resolve() if parsed.path else document.resolve()
            self.assertTrue(resolved.is_relative_to(root.resolve()), (document, target))
            self.assertTrue(resolved.is_file(), (document, target))
            if parsed.fragment and resolved.suffix == ".md":
                anchors = {heading_id(heading) for heading in ANCHOR.findall(resolved.read_text())}
                self.assertIn(unquote(parsed.fragment), anchors, (document, target))
        for command in SHELL_BLOCK.findall(text):
            result = subprocess.run(["bash", "-n"], input=command, capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, (document, result.stderr))

    def test_installable_payload_is_self_contained(self):
        with tempfile.TemporaryDirectory() as temporary:
            installed = Path(temporary) / "moi-cli"
            shutil.copytree(SKILL_DIR, installed, symlinks=True)
            self.assertEqual({path.name for path in installed.iterdir()}, {"SKILL.md", "references"})
            refs = installed / "references"
            self.assertEqual({path.name for path in refs.iterdir()}, PUBLIC_REFERENCE_DIRECTORIES)
            for path in installed.rglob("*"):
                self.assertFalse(path.is_symlink(), path)
                if not path.is_file():
                    continue
                self.assertEqual(path.suffix, ".md", path)
                self.assertIsNone(INTERNAL_REFERENCE.search(path.read_text()), path)
                self.assert_markdown_works(path, installed)

    def test_repository_guides_link_to_public_installation_and_references(self):
        for name in ("README.md", "USAGE.md", "USAGE.en.md"):
            self.assert_markdown_works(ROOT / name, ROOT)


if __name__ == "__main__":
    unittest.main()
