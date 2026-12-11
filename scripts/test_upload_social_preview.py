"""Tests for upload-social-preview.py helpers."""

from __future__ import annotations

import importlib.util
import sys
import unittest
from pathlib import Path

_SCRIPT = Path(__file__).resolve().parent / "upload-social-preview.py"
_spec = importlib.util.spec_from_file_location("upload_social_preview", _SCRIPT)
usp = importlib.util.module_from_spec(_spec)
sys.modules["upload_social_preview"] = usp
assert _spec.loader is not None
_spec.loader.exec_module(usp)


class TestIsAuthGate(unittest.TestCase):
    def test_login_url(self) -> None:
        self.assertTrue(usp.is_auth_gate("https://github.com/login", ""))

    def test_confirm_access_heading(self) -> None:
        self.assertTrue(
            usp.is_auth_gate(
                "https://github.com/coolify-terraform/terraform-provider-coolify/settings",
                "Confirm access",
            )
        )

    def test_settings_ok(self) -> None:
        self.assertFalse(
            usp.is_auth_gate(
                "https://github.com/coolify-terraform/terraform-provider-coolify/settings",
                "Settings: coolify-terraform/terraform-provider-coolify",
            )
        )


class TestIsConfirmResponse(unittest.TestCase):
    def test_put_200(self) -> None:
        self.assertTrue(
            usp.is_confirm_response(
                "PUT",
                "https://github.com/upload/repository-images/1969309",
                200,
            )
        )

    def test_policy_post_is_not_confirm(self) -> None:
        self.assertFalse(
            usp.is_confirm_response(
                "POST",
                "https://github.com/upload/policies/repository-images",
                201,
            )
        )

    def test_put_error_is_not_confirm(self) -> None:
        self.assertFalse(
            usp.is_confirm_response(
                "PUT",
                "https://github.com/upload/repository-images/1",
                422,
            )
        )


class TestPublicPreviewOk(unittest.TestCase):
    def test_png_200(self) -> None:
        self.assertTrue(usp.public_preview_ok(200, "image/png"))

    def test_azure_404_html_is_not_proof(self) -> None:
        self.assertFalse(usp.public_preview_ok(404, "text/html"))

    def test_og_url_host_alone_is_not_enough(self) -> None:
        # Callers must check HTTP status, not only "repository-images" in URL.
        self.assertFalse(usp.public_preview_ok(200, "text/html"))


class TestPublicHashMatch(unittest.TestCase):
    def test_matching_png_is_success_without_put(self):
        body = b"\x89PNG-new-card"
        digest = usp.sha256_bytes(body)
        self.assertTrue(usp.public_image_matches(digest, 200, "image/png", body))
        self.assertTrue(usp.upload_succeeded(False, True))

    def test_different_bytes_stay_a_failure(self):
        self.assertFalse(
            usp.public_image_matches(usp.sha256_bytes(b"local"), 200, "image/png", b"old-card")
        )
        self.assertFalse(usp.upload_succeeded(False, False))

    def test_html_200_is_not_a_match(self):
        body = b"<html>not an image</html>"
        self.assertFalse(
            usp.public_image_matches(usp.sha256_bytes(body), 200, "text/html; charset=utf-8", body)
        )

    def test_put_still_counts(self):
        self.assertTrue(usp.upload_succeeded(True, False))

    def test_img_src_ignores_data_canonical_src(self):
        html = (
            '<img src="https://repository-images.githubusercontent.com/1/abc" '
            'data-canonical-src="https://repository-images.githubusercontent.com/9/zzz">'
        )
        self.assertEqual(
            usp.repository_image_url(html),
            "https://repository-images.githubusercontent.com/1/abc",
        )

    def test_img_src_beats_a_generic_og_image(self):
        html = (
            '<meta property="og:image" content="https://example.com/default.png">'
            '<img alt="Social preview" src="https://repository-images.githubusercontent.com/1/abc">'
        )
        self.assertEqual(
            usp.repository_image_url(html),
            "https://repository-images.githubusercontent.com/1/abc",
        )

    def test_timeout_path_checks_the_public_image(self):
        text = _SCRIPT.read_text(encoding="utf-8")
        main = text.split("def main(", 1)[1]
        self.assertIn("repository_image_url(page.content())", main)
        self.assertIn("upload_succeeded(False, matched)", main)


class TestExtractConfirmHref(unittest.TestCase):
    def test_href(self) -> None:
        href = usp.extract_confirm_href(
            {
                "id": 1,
                "href": "https://repository-images.githubusercontent.com/1/abc",
            }
        )
        self.assertIn("repository-images", href)

    def test_empty(self) -> None:
        self.assertEqual(usp.extract_confirm_href(None), "")
        self.assertEqual(usp.extract_confirm_href({}), "")


if __name__ == "__main__":
    unittest.main()
