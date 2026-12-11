#!/usr/bin/env python3
"""Upload the social preview image to GitHub Settings via Playwright CDP.

GitHub has no API for social preview upload. This script automates the
web UI via Chrome Remote Debugging (CDP).

The file-attachment widget is: POST /upload/policies/repository-images,
POST the file to S3, then PUT /upload/repository-images/{id}. That PUT
is the confirm. Leaving the settings page before it returns 200 aborts
the blob. If the PUT does not return within 20 seconds, a public
repository image whose bytes match the local file is still success.
A new og:image URL is not proof the public PNG exists.

Requires:
  - Chrome running with --remote-debugging-port=9222
  - Signed in to GitHub in the Chrome profile
  - Playwright: pip install playwright

Usage:
  python3 scripts/upload-social-preview.py
"""

from __future__ import annotations

import hashlib
import os
import re
import sys
import threading
import urllib.error
import urllib.request
from typing import Any

REPO = "coolify-terraform/terraform-provider-coolify"
IMAGE_PATH = os.path.join(os.path.dirname(__file__), "..", "assets", "social-preview.png")


def is_auth_gate(url: str, heading: str) -> bool:
    """True when the tab is login, OAuth, or sudo Confirm access."""
    lower = (url or "").lower()
    if any(
        s in lower
        for s in ("github.com/login", "/login/oauth", "confirm_access", "/sessions")
    ):
        return True
    return (heading or "").strip() in (
        "Sign in to GitHub",
        "Confirm access",
        "Authorize",
    )


def is_confirm_response(method: str, url: str, status: int) -> bool:
    """True when GitHub accepted the uploaded repository image asset."""
    return (
        (method or "").upper() == "PUT"
        and "/upload/repository-images/" in (url or "")
        and status == 200
    )


def public_preview_ok(status: int, content_type: str) -> bool:
    """True when the public repository-images URL actually serves an image."""
    return status == 200 and "image/" in (content_type or "")


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def file_sha256(path: str) -> str:
    with open(path, "rb") as handle:
        return sha256_bytes(handle.read())


def public_image_matches(local_sha: str, status: int, content_type: str, body: bytes) -> bool:
    """True when the public response is an image with the local file's SHA-256."""
    if not public_preview_ok(status, content_type):
        return False
    return sha256_bytes(body) == local_sha


def upload_succeeded(put_confirmed: bool, public_match: bool) -> bool:
    """PUT 200 is success. A matching public image is success when that PUT is late."""
    return put_confirmed or public_match


_IMG_SRC = re.compile(
    r"""<img\b[^>]*\ssrc=["']([^"']*repository-images[^"']*)["']""",
    re.IGNORECASE,
)
_OG_PROPERTY_FIRST = re.compile(
    r"""<meta\b[^>]*\bproperty=["']og:image["'][^>]*\bcontent=["']([^"']*repository-images[^"']*)["']""",
    re.IGNORECASE,
)
_OG_CONTENT_FIRST = re.compile(
    r"""<meta\b[^>]*\bcontent=["']([^"']*repository-images[^"']*)["'][^>]*\bproperty=["']og:image["']""",
    re.IGNORECASE,
)


def repository_image_url(html: str) -> str:
    """Prefer the social-preview img. Fall back to an og:image on repository-images."""
    if not html:
        return ""
    image = _IMG_SRC.search(html)
    if image:
        return image.group(1)
    for pattern in (_OG_PROPERTY_FIRST, _OG_CONTENT_FIRST):
        found = pattern.search(html)
        if found:
            return found.group(1)
    return ""


def http_get(url: str) -> tuple[int, str, bytes]:
    request = urllib.request.Request(url, headers={"User-Agent": "terraform-provider-coolify"})
    with urllib.request.urlopen(request, timeout=30) as response:
        content_type = response.headers.get("Content-Type", "")
        return response.status, content_type, response.read()


def extract_confirm_href(payload: dict[str, Any] | None) -> str:
    if not payload:
        return ""
    href = payload.get("href")
    return href if isinstance(href, str) else ""


def main() -> None:
    from playwright.sync_api import sync_playwright

    image = os.path.abspath(IMAGE_PATH)
    if not os.path.exists(image):
        print(f"Image not found: {image}", file=sys.stderr)
        sys.exit(1)

    with sync_playwright() as p:
        browser = p.chromium.connect_over_cdp("http://localhost:9222", timeout=5000)
        if not browser.contexts:
            print(
                "No browser contexts found. Open at least one tab in Chrome and try again.",
                file=sys.stderr,
            )
            browser.close()
            sys.exit(1)
        context = browser.contexts[0]
        page = context.new_page()
        confirmed: dict[str, Any] = {"href": ""}
        done = threading.Event()
        try:
            print(f"PLAN: upload {image}")
            print(f"DO: navigate https://github.com/{REPO}/settings")
            page.goto(
                f"https://github.com/{REPO}/settings",
                wait_until="domcontentloaded",
                timeout=60000,
            )

            heading = page.evaluate(
                "() => ((document.querySelector('h1')||{}).innerText||'')"
            )
            if is_auth_gate(page.url, heading):
                print(f"LOGIN_IN_PROGRESS url={page.url} heading={heading!r}")
                sys.exit(2)

            page.wait_for_function(
                "() => [...document.querySelectorAll('h2')]"
                ".some(h => h.textContent.includes('Social preview'))",
                polling=200,
                timeout=15000,
            )

            def on_response(resp: Any) -> None:
                if not is_confirm_response(resp.request.method, resp.url, resp.status):
                    return
                href = ""
                try:
                    href = extract_confirm_href(resp.json())
                except Exception:
                    href = ""
                confirmed["href"] = href
                done.set()

            page.on("response", on_response)

            page.evaluate(
                """() => {
                for (const h of document.querySelectorAll('h2')) {
                    if (h.textContent.includes('Social preview')) {
                        h.scrollIntoView({ behavior: 'instant', block: 'center' });
                        return;
                    }
                }
            }"""
            )

            page.locator("summary:has-text('Edit')").first.click()
            with page.expect_file_chooser() as fc_info:
                page.locator("label[for='repo-image-file-input']").click()
            fc_info.value.set_files(image)
            print("DO: file selected; waiting for PUT /upload/repository-images/")

            if not done.wait(20):
                matched = False
                url = repository_image_url(page.content())
                if url:
                    try:
                        status, content_type, body = http_get(url)
                        matched = public_image_matches(
                            file_sha256(image), status, content_type, body
                        )
                    except (OSError, urllib.error.URLError) as exc:
                        print(f"FAIL: public image GET {url}: {exc}", file=sys.stderr)
                        sys.exit(1)
                if not upload_succeeded(False, matched):
                    print(
                        "FAIL: confirm PUT /upload/repository-images/ did not return 200"
                        " and the public image does not match the local file",
                        file=sys.stderr,
                    )
                    sys.exit(1)
                print(f"OK: public image matches local file url={url}")
            else:
                print(f"OK: confirm 200 href={confirmed['href']}")
                print(
                    "NEXT: GET the href; success is image/* 200, "
                    "not merely a repository-images og:image URL"
                )
        finally:
            page.close()
            browser.close()


if __name__ == "__main__":
    main()
