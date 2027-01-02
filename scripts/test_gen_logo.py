# SPDX-License-Identifier: GPL-3.0-or-later
"""Unit tests for tools/gen_logo.py."""

import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest import mock
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "tools" / "gen_logo.py"
spec = importlib.util.spec_from_file_location("gen_logo", SCRIPT)
gen_logo = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gen_logo)


class GenLogoTest(unittest.TestCase):
    def test_logo_svg_is_valid_and_matches_committed_assets(self):
        svg = gen_logo.logo_svg()
        root = ET.fromstring(svg)
        self.assertTrue(root.tag.endswith("svg"))
        for rel in ("assets/idroid-logo.svg", "site/idroid-logo.svg"):
            committed = (ROOT / rel).read_text(encoding="utf-8")
            self.assertEqual(svg, committed, rel)

    def test_boot_svg_is_valid_smil_and_matches_committed_assets(self):
        svg = gen_logo.boot_svg()
        root = ET.fromstring(svg)
        self.assertTrue(root.tag.endswith("svg"))
        self.assertNotIn("<script", svg.lower())
        self.assertIn("animate", svg)
        for rel in ("assets/idroid-boot.svg", "site/idroid-boot.svg"):
            committed = (ROOT / rel).read_text(encoding="utf-8")
            self.assertEqual(svg, committed, rel)

    def test_launcher_xml_matches_committed_drawables(self):
        for mono, rel in (
            (False, "app/res/drawable/ic_launcher_foreground.xml"),
            (True, "app/res/drawable/ic_launcher_monochrome.xml"),
        ):
            xml_text = gen_logo.launcher_xml(mono)
            ET.fromstring(xml_text)
            if mono:
                self.assertIn("#FFFFFF", xml_text)
            committed = (ROOT / rel).read_text(encoding="utf-8")
            self.assertEqual(xml_text, committed, rel)

    def test_main_generates_assets_matching_committed(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_root = Path(tmp)
            fake_script = tmp_root / "tools" / "gen_logo.py"
            fake_script.parent.mkdir(parents=True)
            (tmp_root / "app" / "res" / "drawable").mkdir(parents=True)
            (tmp_root / "assets").mkdir(parents=True)
            (tmp_root / "site").mkdir(parents=True)
            with mock.patch.object(gen_logo, "__file__", str(fake_script)):
                gen_logo.main()
            for rel in (
                "assets/idroid-logo.svg",
                "assets/idroid-boot.svg",
                "site/idroid-logo.svg",
                "site/idroid-boot.svg",
                "app/res/drawable/ic_launcher_foreground.xml",
                "app/res/drawable/ic_launcher_monochrome.xml",
            ):
                generated = (tmp_root / rel).read_text(encoding="utf-8")
                ET.fromstring(generated)
                self.assertEqual(generated, (ROOT / rel).read_text(encoding="utf-8"), rel)


if __name__ == "__main__":
    unittest.main()
