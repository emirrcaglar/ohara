"""Isolate stale-bundle recovery from font availability. All responses are local."""
import json
import tempfile
from pathlib import Path

from run import ROOT, PAGES, build, output, profile, sync_playwright


def probe(context, base, scroll, proc):
    observations = []
    for fail_import, fail_links in ((False, False), (True, False), (False, True), (True, True)):
        page = context.new_page()
        attempts = []
        errors = []

        def respond(route):
            # The CSS import uses semicolon-separated weights, the HTML links do not.
            imported = "300;400" in route.request.url
            attempts.append("import" if imported else "link")
            if (fail_import if imported else fail_links):
                route.abort("namenotresolved")
            else:
                route.fulfill(status=200, content_type="text/css", body="/* available */")

        page.route("https://fonts.googleapis.com/**", respond)
        page.on("console", lambda msg: errors.append(msg.text[7:]) if msg.text.startswith("failed:") else None)
        page.add_init_script("""addEventListener('error', e => {
          if (e.target.href) console.log('failed:' + new URL(e.target.href).pathname)
        }, true)""")
        documents = []
        page.on("request", lambda req: documents.append("__ohara_reload" in req.url)
                if req.resource_type == "document" else None)
        page.goto(base + f"/reader?manga=1&page=0&total={PAGES}", wait_until="commit")
        page.wait_for_selector('img[alt="Page 1"]', state="visible")
        page.wait_for_timeout(300)
        page.close()
        assert "link" in attempts
        observations.append(dict(importRequested="import" in attempts,
                                 failImport=fail_import, failLinks=fail_links,
                                 reloads=sum(documents), failedStylesheets=errors))
    return {"observations": observations}


if __name__ == "__main__":
    data = dict(commit=output("git", "rev-parse", "HEAD"), iterations=1,
                viewport=dict(width=1280, height=900), network={}, runs=[])
    with tempfile.TemporaryDirectory(dir=ROOT/"tmp") as tmp, sync_playwright() as pw:
        work = Path(tmp)
        build(work)
        browser = pw.chromium.launch(channel="chrome", args=[
            "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"])
        data["browser"] = browser.version
        try:
            profile(browser, work, "LAN", data, lambda: None, probe)
        finally:
            browser.close()
    (ROOT/"tmp/font-probe.json").write_text(json.dumps(data, indent=2), encoding="utf8")
