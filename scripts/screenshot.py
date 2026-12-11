#!/usr/bin/env python3
# /// script
# requires-python = ">=3.9"
# dependencies = ["playwright>=1.49"]
# ///
"""Regenerate the light/dark README screenshots.

Builds the Go server, serves the repository on a free local port, opens
Edge/Chrome through Playwright, and overwrites:

    preview/preview.webui.filelist.light.png
    preview/preview.webui.filelist.dark.png
    preview/preview.webui.mdpreview.light.png
    preview/preview.webui.mdpreview.dark.png

Usage:
    uv run scripts/screenshot.py                        # headless, random free port
    uv run scripts/screenshot.py --headed               # show the browser while capturing
    uv run scripts/screenshot.py -p 5246                # fixed port
    uv run scripts/screenshot.py -u http://127.0.0.1:5246   # reuse a running ghfs
    uv run scripts/screenshot.py -b "C:/Program Files/Google/Chrome/Application/chrome.exe"

By default the script builds and starts the server itself. It always reuses
the locally installed Edge or Chrome (never downloads a browser); pass
--browser-path when auto-detection does not find yours.
"""

import argparse
import os
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
PREVIEW_DIR = ROOT / "preview"

# Force the requested theme and LXGW font before the app reads localStorage,
# and hide scrollbars so they never show up in the captured frames.
INIT_SCRIPT = """
try {
  localStorage.setItem("theme-mode", "__THEME__");
  localStorage.setItem("font-mode", "lxgw");
} catch (e) {}
document.addEventListener("DOMContentLoaded", () => {
  const style = document.createElement("style");
  style.textContent = "html{scrollbar-width:none}::-webkit-scrollbar{display:none}";
  document.head.appendChild(style);
});
"""


def pick_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def build_server(tmp: Path) -> Path:
    exe = tmp / ("ghfs-screenshot.exe" if os.name == "nt" else "ghfs-screenshot")
    print(f"Building server -> {exe}")
    subprocess.run(["go", "build", "-o", str(exe), "."], cwd=ROOT, check=True)
    return exe


def wait_for_server(proc, url: str, timeout: float = 20.0) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc is not None and proc.poll() is not None:
            raise SystemExit("server exited before it became ready")
        try:
            with urllib.request.urlopen(url, timeout=1) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.15)
    raise SystemExit(f"server did not become ready: {url}")


# Common default browser locations for -b / --browser-path:
#   Windows Chrome  : C:/Program Files/Google/Chrome/Application/chrome.exe
#   Windows Edge    : C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe
#   Linux Chrome    : /usr/bin/google-chrome
#   Linux Edge      : /usr/bin/microsoft-edge
#   Linux Chromium  : /usr/bin/chromium
def launch_browser(pw, headed: bool, browser_path=None):
    if browser_path:
        return pw.chromium.launch(executable_path=browser_path, headless=not headed)
    # Only reuse an already installed Edge/Chrome; never download one.
    for channel in ("msedge", "chrome"):
        try:
            return pw.chromium.launch(channel=channel, headless=not headed)
        except Exception:
            continue
    raise SystemExit(
        "no local Edge/Chrome found; pass its path explicitly, e.g.\n"
        '  uv run scripts/screenshot.py -b "C:/Program Files/Google/Chrome/Application/chrome.exe"'
    )


def open_page(browser, width: int, height: int, scale: float, theme: str):
    context = browser.new_context(
        viewport={"width": width, "height": height},
        device_scale_factor=scale,
        color_scheme=theme,
        locale="zh-CN",
    )
    context.add_init_script(INIT_SCRIPT.replace("__THEME__", theme))
    return context, context.new_page()


def wait_for_fonts(page, timeout_ms: int = 8000) -> None:
    # The LXGW webfont comes from a CDN; fall back gracefully when offline.
    try:
        page.wait_for_function("document.fonts.status === 'loaded'", timeout=timeout_ms)
    except Exception:
        pass


def shoot_filelist(browser, base: str, scale: float, theme: str, out: Path) -> None:
    context, page = open_page(browser, 1120, 900, scale, theme)
    try:
        page.goto(base + "/", wait_until="domcontentloaded")
        page.wait_for_selector("#file-list tr td.col-name", timeout=15000)
        wait_for_fonts(page)
        page.wait_for_timeout(400)
        page.evaluate("window.scrollTo(0, 0)")
        page.screenshot(path=str(out), full_page=True)
    finally:
        context.close()
    print(f"wrote {out}")


def shoot_mdpreview(browser, base: str, scale: float, theme: str, out: Path) -> None:
    context, page = open_page(browser, 1200, 1150, scale, theme)
    try:
        page.goto(base + "/docs/?file=example.md", wait_until="domcontentloaded")
        page.wait_for_selector("#preview-view:not([hidden])", timeout=15000)
        page.wait_for_selector("#md-content h1", timeout=15000)
        wait_for_fonts(page)
        page.wait_for_timeout(500)
        page.evaluate("window.scrollTo(0, 0)")
        page.screenshot(path=str(out), full_page=False)
    finally:
        context.close()
    print(f"wrote {out}")


def capture_all(base: str, args) -> None:
    with sync_playwright() as pw:
        browser = launch_browser(pw, args.headed, args.browser_path)
        try:
            for theme in ("light", "dark"):
                shoot_filelist(
                    browser, base, args.scale, theme,
                    PREVIEW_DIR / f"preview.webui.filelist.{theme}.png",
                )
                shoot_mdpreview(
                    browser, base, args.scale, theme,
                    PREVIEW_DIR / f"preview.webui.mdpreview.{theme}.png",
                )
        finally:
            browser.close()


def main() -> None:
    parser = argparse.ArgumentParser(description="Regenerate light/dark README screenshots")
    parser.add_argument("--dir", default=str(ROOT), help="directory to serve (default: repo root)")
    parser.add_argument("--scale", type=float, default=2.0, help="device scale factor (default: 2)")
    parser.add_argument("--headed", action="store_true", help="show the browser window")
    parser.add_argument(
        "-p", "--port", type=int, default=0,
        help="port for the local ghfs instance, 0 picks a free one (e.g. -p 5246)",
    )
    parser.add_argument(
        "-u", "--webui-url", default=None,
        help="reuse an already running ghfs instead of building/starting one "
             "(e.g. -u http://127.0.0.1:5246)",
    )
    parser.add_argument(
        "-b", "--browser-path", default=None,
        help='path to a Chrome/Edge executable, otherwise auto-detect; see the '
             'common locations commented above launch_browser '
             '(e.g. -b "C:/Program Files/Google/Chrome/Application/chrome.exe")',
    )
    args = parser.parse_args()

    PREVIEW_DIR.mkdir(parents=True, exist_ok=True)

    # Reuse a server the user already started, e.g. -u http://127.0.0.1:5246
    if args.webui_url:
        base = args.webui_url.rstrip("/")
        wait_for_server(None, base + "/api/list?path=/")
        capture_all(base, args)
        return

    with tempfile.TemporaryDirectory(prefix="ghfs-shot-") as tmp:
        exe = build_server(Path(tmp))
        port = args.port or pick_port()  # e.g. -p 5246, otherwise any free port
        base = f"http://127.0.0.1:{port}"
        proc = subprocess.Popen(
            [str(exe), "--dir", args.dir, "--host", "127.0.0.1", "--port", str(port)],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        try:
            wait_for_server(proc, base + "/api/list?path=/")
            capture_all(base, args)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
            sys.stdout.flush()


if __name__ == "__main__":
    main()
