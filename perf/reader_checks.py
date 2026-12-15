"""Functional checks for the reader changes. No timings from intercepted requests."""

import tempfile
from pathlib import Path

from run import PAGES, ROOT, build, profile, sync_playwright


def loaded(page, number):
    page.wait_for_function(
        """number => [...document.images].some(img => {
          if (img.alt !== 'Page ' + number || img.naturalWidth !== 1200) return false
          const b = img.getBoundingClientRect()
          return b.width && document.elementFromPoint(b.x+b.width/2,b.y+b.height/2) === img
        })""",
        arg=number, timeout=15000,
    )


def check(context, base, scroll, proc):
    page = context.new_page()
    url = base + f"/reader?manga=1&page=4&total={PAGES}"
    if scroll:
        page.set_viewport_size({"width": 390, "height": 844})
    preferences = {
        "reader.rightToLeftSwipeForManga": "true",
        "reader.scrollReadingForManga": str(scroll).lower(),
    }
    page.route("**/api/preferences", lambda route: route.fulfill(json={"preferences": preferences}))
    # Keep a neighbor outstanding. The avatar should wait unless requested.
    pending = []
    page.route("**/api/manga/1/page/3?*", pending.append)
    page.goto(url, wait_until="domcontentloaded")
    loaded(page, 5)
    assert len(pending) == 1
    avatar = page.locator('img[alt="User avatar"]')
    assert avatar.count() == 0
    if not scroll:
        page.locator("aside a").first.focus()
        avatar.wait_for(state="attached")
    pending.pop().continue_()
    avatar.wait_for(state="attached")
    if scroll:
        page.locator('[data-page="5"]').evaluate("el => el.scrollIntoView()")
    else:
        page.keyboard.press("ArrowLeft")
    loaded(page, 6)
    # Reverse direction after a burst, with a nonzero starting page.
    previous = 5
    for target in (6, 7, 8, 7):
        if scroll:
            page.locator(f'[data-page="{target}"]').evaluate("el => el.scrollIntoView()")
        else:
            page.keyboard.press("ArrowLeft" if target > previous else "ArrowRight")
        previous = target
        page.wait_for_timeout(60)
    loaded(page, 8)
    page.close()

    page = context.new_page()
    blocked = []
    if scroll:
        # Hold the request until the app's timeout releases the default reader.
        page.route("**/api/preferences", blocked.append)
    else:
        page.route("**/api/preferences", lambda route: route.fulfill(status=500))
    page.goto(url, wait_until="commit")
    loaded(page, 5)
    page.keyboard.press("ArrowRight")
    loaded(page, 6)
    if scroll:
        assert len(blocked) == 1
        blocked[0].abort()
    page.close()

    # The first missing versioned bundle must still trigger a recovery.
    page = context.new_page()
    documents = []
    page.on("request", lambda req: documents.append(req.url)
            if req.resource_type == "document" else None)
    page.route("**/assets/index-*.js", lambda route: route.abort(), times=1)
    page.goto(url, wait_until="commit")
    loaded(page, 5)
    assert len(documents) == 2 and "__ohara_reload" in documents[1], documents
    page.close()
    return {}


if __name__ == "__main__":
    data = dict(iterations=1, viewport=dict(width=1280, height=900), network={}, runs=[])
    with tempfile.TemporaryDirectory(dir=ROOT / "tmp") as tmp, sync_playwright() as pw:
        work = Path(tmp)
        build(work)
        browser = pw.chromium.launch(
            channel="chrome", args=["--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"]
        )
        try:
            profile(browser, work, "LAN", data, lambda: None, check)
        finally:
            browser.close()
    print("Reader checks passed")
