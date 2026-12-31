"""Smoke-test the built demo with Playwright and a local Chrome installation."""

import argparse
import functools
import http.server
import subprocess
import tempfile
import threading
from pathlib import Path

from playwright.sync_api import sync_playwright


def check(browser, url, binary, work, width, screenshot):
    page = browser.new_page(viewport={"width": width, "height": 830})
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.goto(url)
    page.locator("#download").wait_for(timeout=25000)
    assert page.locator("#project").input_value() == "/work/api"
    assert "Retry-After" in page.inner_text("#turns")
    if screenshot and width == 1200:
        page.screenshot(path=screenshot, full_page=True)
    archive = work / "demo.zip"
    archive.write_bytes(page.request.get(url + "codex-demo.zip").body())
    restored = work / "restored"
    subprocess.run([binary, "restore", "-to", restored, archive], check=True)
    total = sum(p.stat().st_size for p in restored.rglob("*.jsonl"))
    for directory in ["", "/work/store", "unknown", "/work/api"]:
        page.select_option("#project", directory)
        hits = page.locator("#results button")
        args = ["-project", directory] if directory else []
        expected = subprocess.check_output(
            [binary, "find", "-text", "HTTP 429", *args, archive], text=True
        ).splitlines()
        assert hits.count() == len(expected) == (1 if directory else 3)
        assert page.inner_text("#progress") == f"3/3 files · {total}/{total} bytes verified"
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        for i, path in enumerate(expected):
            row = hits.nth(i)
            assert row.get_attribute("data-path") == path
            row.click()
            if directory:
                assert page.inner_text("#project-note") == ("Unknown project" if directory == "unknown" else directory)
            with page.expect_download() as download:
                page.click("#download")
            assert download.value.path().read_bytes() == (restored / path).read_bytes()
    for query in ["retry-after", ""]:
        page.fill("#query", query)
        assert page.locator("#results button").count() == 0
        assert page.locator("#download").get_attribute("href") is None
    page.get_by_role("button", name="Retry-After", exact=True).click()
    assert page.locator("#download").is_visible()
    assert not errors, errors
    page.close()
    print(f"{width}px: filters, counts and restored bytes match")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--url", help="Published demo URL with trailing slash")
    parser.add_argument("--screenshot", type=Path)
    args = parser.parse_args()
    url = args.url
    if not url:
        folder = Path(__file__).resolve().parents[1] / "web"
        handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(folder))
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        url = f"http://127.0.0.1:{server.server_port}/"
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel="chrome")
        for width in [1200, 390]:
            with tempfile.TemporaryDirectory() as tmp:
                check(browser, url, args.binary.resolve(), Path(tmp), width, args.screenshot)
        browser.close()
