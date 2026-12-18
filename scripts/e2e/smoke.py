#!/usr/bin/env python3
"""Jotty browser e2e smoke test (real Chromium via Playwright).

Builds a temporary jotty binary (or uses --bin), initializes a throwaway data
directory on a free localhost port, starts the server and walks the critical
user paths in a real browser (1440x900):

  login -> publish real note -> add reaction -> failed remove rollback ->
  failed add rollback -> rapid triple click (single request) -> pin ->
  inline edit + tag sync -> unpin, with reload persistence checks.

Usage:
  python scripts/e2e/smoke.py
  python scripts/e2e/smoke.py --bin /path/to/jotty
  python scripts/e2e/smoke.py --keep   # keep temp data dir + server log

Requirements:
  - Go toolchain in PATH (unless --bin is given)
  - Python 3.9+ with `pip install playwright` and
    `python -m playwright install chromium`

This script is intentionally not part of the default CI job: it downloads and
drives a real browser, which is slower and more environment-sensitive than the
Go/node unit suites. Run it locally before every release.
"""

import argparse
import asyncio
import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
USERNAME = "tester"
PASSWORD = "Testpass12345"
REACT_ROUTE = "**/memo/*/react"


def free_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def wait_http(url, timeout=30.0, proc=None):
    deadline = time.time() + timeout
    last_err = None
    while time.time() < deadline:
        if proc is not None and proc.poll() is not None:
            raise RuntimeError(f"jotty server exited early with code {proc.returncode}")
        try:
            with urllib.request.urlopen(url, timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception as exc:  # noqa: BLE001 - polling until ready
            last_err = exc
        time.sleep(0.2)
    raise RuntimeError(f"server did not become ready at {url}: {last_err}")


async def toast_list(page):
    return await page.evaluate(
        "() => [...document.querySelectorAll('.toast')].map(t => t.textContent.trim())"
    )


def toast_hits(items, needle):
    return sum(1 for t in items if needle in t)


async def card_state(card):
    return await card.evaluate(
        """el => ({
            noteId: el.dataset.noteId,
            demo: el.dataset.demo || '',
            pinned: el.dataset.pinned,
            pinnedClass: el.classList.contains('is-pinned'),
            raw: el.dataset.raw,
            tags: el.dataset.tags || '',
            visTags: [...el.querySelectorAll('.note-card__meta-line--sub .vis-tag')].map(x => x.textContent.trim()),
            tagChips: [...el.querySelectorAll('.note-card__tags .tag-chip')].map(a => a.textContent.trim()),
            pills: [...el.querySelectorAll('.reaction-pill')].map(p => ({
                emoji: p.dataset.emoji,
                count: p.dataset.count,
                pressed: p.getAttribute('aria-pressed'),
                pending: p.dataset.pending || '',
                leaving: p.dataset.leaving || '',
                opacity: p.style.opacity || '',
            })),
        })"""
    )


async def run_checks(base, out_dir):
    from playwright.async_api import async_playwright

    passed = 0

    def check(cond, msg):
        nonlocal passed
        if not cond:
            raise AssertionError(msg)
        passed += 1
        print(f"  ok: {msg}", flush=True)

    async with async_playwright() as p:
        browser = await p.chromium.launch()
        context = await browser.new_context(viewport={"width": 1440, "height": 900})
        page = await context.new_page()
        page_errors = []
        page.on("pageerror", lambda e: page_errors.append(str(e)))
        try:
            await page.goto(base + "/login")
            await page.fill('input[name="username"]', USERNAME)
            await page.fill('input[name="password"]', PASSWORD)
            await page.click('button[type="submit"]')
            await page.wait_for_load_state("networkidle")

            # 1. Publish a new note: real id, success toast, no demo notice.
            # v0.22.0: tags live in their own input, never as #tag in the body.
            # v0.23.0 (scheme A): the tag field lives in a popover behind a bottom-bar icon.
            await page.fill("[data-editor-input]", "e2e 冒烟笔记")
            check(await page.evaluate("() => document.querySelector('[data-tag-pop]').hidden"),
                  "tag popover starts closed")
            await page.click("[data-tag-toggle]")
            await page.wait_for_selector("[data-tag-pop]:not([hidden])", timeout=2000)
            await page.fill("[data-tag-input]", "quality ")
            await page.wait_for_timeout(150)
            editor_tags = await page.evaluate(
                "() => [...document.querySelectorAll('.editor__tag-label')].map(e => e.textContent.trim())"
            )
            badge = await page.evaluate("""() => {
                const c = document.querySelector('[data-tag-count]');
                return c && !c.hidden ? c.textContent.trim() : '';
            }""")
            check(editor_tags == ["quality"], "tag input adds a chip to the editor")
            check(badge == "1", "tag button badge shows selected count")
            await page.click("[data-publish]")
            card = page.locator(".note-card", has_text="e2e 冒烟笔记").first
            await card.wait_for(timeout=12000)
            await page.wait_for_timeout(1000)
            state = await card_state(card)
            ts = await toast_list(page)
            publish_label = await page.evaluate("() => document.querySelector('[data-publish]').textContent.trim()")
            check(publish_label == "发布", "publish button returns to a single label after publish")
            check(await page.evaluate("() => document.querySelector('[data-tag-pop]').hidden"),
                  "tag popover closes after publish")
            check(bool(state["noteId"]) and state["noteId"].isdigit(), "publish gives card a numeric real id")
            check(toast_hits(ts, "笔记已发布") >= 1, "publish shows success toast")
            check(not any("演示模式" in t for t in ts), "publish shows no demo toast")
            check(state["tags"].split() == ["quality"], "publish stores tag in separate data-tags field")
            check("quality" in state["tagChips"], "publish renders tag chip from tags field")
            check("#quality" not in state["raw"], "published body has no inline #tag")
            check(state["visTags"] == [], "public optimistic card shows no visibility chip")
            note_id = state["noteId"]

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check(state["demo"] == "0", "published note reloads as SSR real card")
            check("quality" in state["tagChips"], "tag chip persists after reload")
            check(state["visTags"] == [], "public card keeps no visibility chip after reload")

            # 2. Add a reaction via the picker; persists across reload.
            await card.locator('[data-action="add-reaction"]').click()
            await page.wait_for_selector(".reaction-picker", timeout=3000)
            items = page.locator(".reaction-picker .reaction-picker__item")
            check(await items.count() > 2, "reaction picker lists emoji")
            emoji_a = (await items.nth(0).inner_text()).strip()
            before = await toast_list(page)
            await items.nth(0).click()
            await page.wait_for_timeout(600)
            state = await card_state(card)
            after = await toast_list(page)
            check(any(x["emoji"] == emoji_a and x["pressed"] == "true" and x["count"] == "1" for x in state["pills"]),
                  "reaction pill added and active")
            check(toast_hits(after, "演示模式") == toast_hits(before, "演示模式"),
                  "reaction add shows no demo toast")

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check(any(x["emoji"] == emoji_a and x["pressed"] == "true" for x in state["pills"]),
                  "added reaction persists after reload")

            # 3. Failed remove of the last reaction rolls the pill back in place.
            async def fail_handler(route):
                await route.fulfill(status=500, content_type="application/json",
                                    body='{"ok":false,"message":"服务器开小差了"}')

            await page.route(REACT_ROUTE, fail_handler)
            before = await toast_list(page)
            await card.locator(f'.reaction-pill[data-emoji="{emoji_a}"]').click()
            await page.wait_for_timeout(700)
            state = await card_state(card)
            after = await toast_list(page)
            check(any(x["emoji"] == emoji_a and x["pressed"] == "true" and x["count"] == "1"
                      and x["leaving"] == "" and x["opacity"] == "" and x["pending"] == ""
                      for x in state["pills"]),
                  "failed remove rolls pill back (active, visible, not pending)")
            check(toast_hits(after, "服务器开小差了") > toast_hits(before, "服务器开小差了"),
                  "failed remove shows error toast")
            await page.unroute(REACT_ROUTE, fail_handler)

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check(any(x["emoji"] == emoji_a and x["pressed"] == "true" for x in state["pills"]),
                  "failed remove leaves server state unchanged")

            # 4. Failed add of a new reaction removes the optimistic pill.
            await page.route(REACT_ROUTE, fail_handler)
            before = await toast_list(page)
            await card.locator('[data-action="add-reaction"]').click()
            await page.wait_for_selector(".reaction-picker", timeout=3000)
            emoji_b = (await items.nth(1).inner_text()).strip()
            await items.nth(1).click()
            await page.wait_for_timeout(700)
            state = await card_state(card)
            after = await toast_list(page)
            check(not any(x["emoji"] == emoji_b for x in state["pills"]),
                  "failed new reaction removes optimistic pill")
            check(toast_hits(after, "服务器开小差了") > toast_hits(before, "服务器开小差了"),
                  "failed add shows error toast")
            await page.unroute(REACT_ROUTE, fail_handler)

            # 5. Rapid triple click while the request is in flight -> one request.
            hits = []

            async def slow_handler(route):
                hits.append(route.request.url)
                await asyncio.sleep(0.45)
                await route.continue_()

            await page.route(REACT_ROUTE, slow_handler)
            pill = card.locator(f'.reaction-pill[data-emoji="{emoji_a}"]')
            await pill.evaluate("el => { el.click(); el.click(); el.click(); }")
            await page.wait_for_timeout(1100)
            state = await card_state(card)
            check(len(hits) == 1, "rapid clicks while pending send exactly one request")
            check(not any(x["emoji"] == emoji_a for x in state["pills"]),
                  "single toggle removed the last reaction")
            await page.unroute(REACT_ROUTE, slow_handler)

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check(not any(x["emoji"] == emoji_a for x in state["pills"]),
                  "reaction removal persists after reload")

            # 6. Pin via the note menu: real toast + state, persists.
            await card.locator("[data-note-more]").click()
            pin_item = page.locator('[data-note-menu] [data-action="pin"]').first
            await pin_item.wait_for(state="visible", timeout=3000)
            before = await toast_list(page)
            await pin_item.click()
            await page.wait_for_timeout(700)
            state = await card_state(card)
            after = await toast_list(page)
            check(state["pinned"] == "1" and state["pinnedClass"], "pin toggles on")
            check(toast_hits(after, "已置顶") > toast_hits(before, "已置顶")
                  and not any("演示模式" in t for t in after),
                  "pin shows real toast without demo notice")

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check(state["pinned"] == "1" and state["pinnedClass"], "pinned state persists after reload")

            # 7. Inline edit: save toast, tags sync, reload persists.
            await card.locator("[data-note-more]").click()
            edit_item = page.locator('[data-note-menu] [data-action="edit"]').first
            await edit_item.wait_for(state="visible", timeout=3000)
            await edit_item.click()
            await page.wait_for_selector(".note-card.is-editing [data-editor-input]", timeout=3000)
            edit_label = await page.evaluate(
                "() => document.querySelector('.note-card.is-editing [data-publish]').textContent.trim()"
            )
            check(edit_label == "修改", "inline edit button reads 修改")
            before = await toast_list(page)
            check(await page.evaluate("() => document.querySelector('.note-card.is-editing [data-tag-pop]').hidden"),
                  "inline tag popover starts closed")
            await page.fill(".note-card.is-editing [data-editor-input]",
                            "e2e 冒烟笔记已编辑 [GitHub](https://github.com) [未知](https://example.com)")
            # Editor preview renders the same external-link logo as the card.
            await page.click(".note-card.is-editing [data-editor-tab='preview']")
            await page.wait_for_selector(".note-card.is-editing [data-editor-preview] .link-logo--github", timeout=4000)
            preview_logos = await page.evaluate(
                "() => document.querySelectorAll('.note-card.is-editing [data-editor-preview] .link-logo').length"
            )
            check(preview_logos == 1, "editor preview renders GitHub logo only for known domain")
            await page.click(".note-card.is-editing [data-editor-tab='write']")
            await page.click(".note-card.is-editing [data-tag-toggle]")
            await page.wait_for_selector(".note-card.is-editing [data-tag-pop]:not([hidden])", timeout=2000)
            edit_tags = await page.evaluate(
                "() => [...document.querySelectorAll('.note-card.is-editing .editor__tag-label')].map(e => e.textContent.trim())"
            )
            check(edit_tags == ["quality"], "inline edit restores existing tags as chips")
            await page.fill(".note-card.is-editing [data-tag-input]", "batch3")
            await page.keyboard.press("Enter")
            await page.wait_for_timeout(150)
            await page.click(".note-card.is-editing [data-publish]")
            await page.wait_for_timeout(1200)
            state = await card_state(card)
            after = await toast_list(page)
            check("已编辑" in state["raw"], "edit updates card content")
            check("#" not in state["raw"], "edited body has no inline #tag")
            check(toast_hits(after, "已保存") > toast_hits(before, "已保存")
                  and not any("演示模式" in t for t in after),
                  "real edit shows saved toast without demo notice")
            check(any("batch3" in t for t in state["tagChips"]), "edit syncs tag chips immediately")
            check("quality" in state["tagChips"], "edit keeps existing tags")
            check(state["visTags"] == [], "editing a public note keeps no visibility chip")
            card_logos = await card.evaluate("""el => ({
                total: el.querySelectorAll('.note-card__content .link-logo').length,
                github: !!el.querySelector('.note-card__content .link-logo--github'),
            })""")
            check(card_logos["total"] == 1 and card_logos["github"],
                  "card renders GitHub logo only for known external link")

            await page.reload()
            await page.wait_for_load_state("networkidle")
            card = page.locator(f'.note-card[data-note-id="{note_id}"]')
            await card.scroll_into_view_if_needed()
            state = await card_state(card)
            check("e2e 冒烟笔记已编辑" in state["raw"], "edit persists after reload")
            check(state["tags"].split() == ["quality", "batch3"], "edited tags persist after reload")
            check(await card.evaluate("el => !!el.querySelector('.note-card__content .link-logo--github')"),
                  "external link logo persists after reload")

            # 8. Unpin again and verify.
            await card.locator("[data-note-more]").click()
            pin_item = page.locator('[data-note-menu] [data-action="pin"]').first
            await pin_item.wait_for(state="visible", timeout=3000)
            await pin_item.click()
            await page.wait_for_timeout(600)
            state = await card_state(card)
            check(state["pinned"] == "0" and not state["pinnedClass"], "unpin toggles off")

            check(not page_errors, f"no uncaught page errors: {page_errors}")
            await page.screenshot(path=str(Path(out_dir) / "e2e-final.png"))
            return passed
        except Exception:
            try:
                await page.screenshot(path=str(Path(out_dir) / "e2e-failure.png"))
            except Exception:
                pass
            raise
        finally:
            await browser.close()


def build_binary(out_dir):
    exe = "jotty.exe" if os.name == "nt" else "jotty"
    out = Path(out_dir) / exe
    cmd = ["go", "build", "-trimpath", "-ldflags", "-s -w -X main.Version=e2e", "-o", str(out), "./cmd/jotty"]
    res = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True)
    if res.returncode != 0:
        raise RuntimeError(f"go build failed:\n{res.stdout}\n{res.stderr}")
    return out


def main():
    parser = argparse.ArgumentParser(description="Jotty real-browser e2e smoke test")
    parser.add_argument("--port", type=int, default=0, help="port to use (default: pick a free port)")
    parser.add_argument("--bin", default="", help="use an existing jotty binary instead of building")
    parser.add_argument("--keep", action="store_true", help="keep temp data dir, logs and screenshots")
    args = parser.parse_args()

    tmp = Path(tempfile.mkdtemp(prefix="jotty-e2e-"))
    log_path = tmp / "server.log"
    proc = None
    log_fh = None
    ok = False
    try:
        if args.bin:
            binary = Path(args.bin).resolve()
            if not binary.is_file():
                raise RuntimeError(f"--bin not found: {binary}")
        else:
            print("building jotty...", flush=True)
            binary = build_binary(tmp)
        port = args.port or free_port()
        base = f"http://127.0.0.1:{port}"
        data_dir = tmp / "data"
        init = subprocess.run(
            [str(binary), "init", "--data-dir", str(data_dir),
             "--username", USERNAME, "--password", PASSWORD,
             "--listen", f"127.0.0.1:{port}", "--site-url", base],
            capture_output=True, text=True,
        )
        if init.returncode != 0:
            raise RuntimeError(f"jotty init failed:\n{init.stdout}\n{init.stderr}")
        print(f"starting jotty on {base} (data: {data_dir})", flush=True)
        log_fh = open(log_path, "w", encoding="utf-8")
        proc = subprocess.Popen(
            [str(binary), "serve", "--data-dir", str(data_dir), "--listen", f"127.0.0.1:{port}"],
            stdout=log_fh, stderr=subprocess.STDOUT, cwd=ROOT,
        )
        wait_http(base + "/login", timeout=30, proc=proc)
        passed = asyncio.run(run_checks(base, tmp))
        ok = True
        print(f"\nE2E SMOKE PASSED ({passed} checks)")
        return 0
    except ImportError:
        print("playwright is not installed. Run: pip install playwright && python -m playwright install chromium", file=sys.stderr)
        return 2
    except Exception as exc:  # noqa: BLE001 - top-level CLI reporting
        print(f"\nE2E SMOKE FAILED: {exc}", file=sys.stderr)
        if log_path.exists():
            print(f"server log: {log_path}", file=sys.stderr)
            print(log_path.read_text(encoding="utf-8", errors="replace")[-2000:], file=sys.stderr)
        return 1
    finally:
        if proc is not None and proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
        if log_fh is not None:
            log_fh.close()
        if ok and not args.keep:
            shutil.rmtree(tmp, ignore_errors=True)
        else:
            print(f"artifacts kept at: {tmp}")


if __name__ == "__main__":
    sys.exit(main())
