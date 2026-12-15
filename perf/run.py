"""Run from the repository root with python perf/run.py."""

import argparse
import datetime
import importlib.metadata
import json
import os
import platform
import socket
import subprocess
import tempfile
import time
from pathlib import Path

from build_perf import PAGES, ROOT, build
from playwright.sync_api import sync_playwright

PROFILES = {
    "Localhost": [0, 0, 0],
    "LAN": [5, 100, 0],
    "Remote broadband": [50, 50, 0],
    "Mobile": [100, 10, 0.5],
    "Poor connection": [200, 2, 2],
}
CONFIG = {"pages": PAGES, "dwell": 250, "interval": 60}
HERE = Path(__file__).parent


def output(*cmd):
    return subprocess.check_output(cmd, text=True).strip()


def read(proc):
    line = proc.stdout.readline()
    if not line:
        raise RuntimeError("Network helper exited")
    return json.loads(line)


def ask(proc, command):
    print(command, file=proc.stdin, flush=True)
    return read(proc)


def journey(context, base, scroll, proc):
    page = context.new_page()
    page.add_init_script("""
      if (!sessionStorage.getItem('benchOrigin'))
        sessionStorage.setItem('benchOrigin', String(performance.timeOrigin))
      window.paints = []
      new MutationObserver(records => {
        for (const r of records) for (const el of r.addedNodes) {
          if (el.nodeType !== 1) continue
          for (const img of el.matches('img') ? [el] : el.querySelectorAll('img'))
            if (img.alt.startsWith('Page ')) img.setAttribute('elementtiming',
              new URL(location.href).searchParams.get('manga') + ':' + img.alt)
        }
      }).observe(document,{childList:true,subtree:true})
      new PerformanceObserver(list => {
        for (const e of list.getEntries()) window.paints.push([e.identifier,e.renderTime,e.loadTime])
      }).observe({type:'element',buffered:true})
    """)
    requests = {}
    session = context.new_cdp_session(page)
    session.send("Network.enable")

    active = None

    def begin(e):
        nonlocal active
        url = e["request"]["url"]
        if e["type"] == "Document":
            active = e["loaderId"]
            for record in requests.values():
                if "end" not in record and "error" not in record:
                    record["superseded"] = True
        if url.startswith(base + "/"):
            requests[e["requestId"]] = {
                "path": url[len(base) :],
                "method": e["request"]["method"],
                "start": e["timestamp"],
                "bytes": 0,
                "superseded": active != e["loaderId"],
            }

    def update(e, **values):
        if e["requestId"] in requests:
            requests[e["requestId"]].update(values)

    session.on("Network.requestWillBeSent", begin)

    def chunk(e):
        r = requests.get(e["requestId"])
        if r:
            r["bytes"] += e["encodedDataLength"]

    session.on("Network.dataReceived", chunk)
    session.on(
        "Network.responseReceived",
        lambda e: update(
            e,
            status=e["response"]["status"],
            disk=e["response"].get("fromDiskCache", False),
            headers=e["timestamp"],
        ),
    )
    session.on(
        "Network.loadingFinished",
        lambda e: update(e, end=e["timestamp"], bytes=e["encodedDataLength"]),
    )
    session.on(
        "Network.loadingFailed",
        lambda e: update(e, error=e["errorText"], canceled=e.get("canceled", False)),
    )
    session.on("Network.requestServedFromCache", lambda e: update(e, cached=True))
    before = ask(proc, "stats")
    page.goto(base + f"/reader?manga=1&page=0&total={PAGES}", wait_until="commit", timeout=90000)
    page.wait_for_selector('img[alt="Page 1"]', state="attached", timeout=90000)
    offset = page.evaluate("performance.timeOrigin - Number(sessionStorage.benchOrigin)")
    events = page.evaluate((HERE / "reader.js").read_text(), dict(CONFIG, scroll=scroll))
    # Count the deferred avatar in traffic even if it starts after page transfers drain.
    # All presentation timings have already been captured.
    page.wait_for_function(
        """() => [...document.images].some(img =>
          img.alt === 'User avatar' && img.complete && img.naturalWidth > 0)""",
        timeout=120000,
    )
    page.wait_for_timeout(650)
    deadline = time.monotonic() + 120
    while any(
        "end" not in r and "error" not in r and not r.get("superseded") for r in requests.values()
    ):
        if time.monotonic() > deadline:
            raise TimeoutError("Unfinished Ohara requests")
        page.wait_for_timeout(100)
    after = ask(proc, "stats")
    resources = page.evaluate("""() => performance.getEntriesByType('resource')
      .filter(r=>r.name.startsWith(location.origin+'/')).map(r=>[new URL(r.name).pathname,
        r.startTime,r.responseStart,r.responseEnd,r.transferSize,r.encodedBodySize])""")
    paints = page.evaluate("window.paints")
    page.close()
    return {
        "events": events,
        "requests": list(requests.values()),
        "resources": resources,
        "before": before,
        "after": after,
        "paints": paints,
        "reloadMs": offset,
    }


def profile(browser, work, name, data, save, measure=journey):
    wsl = ["wsl.exe", "-d", "Ubuntu", "--"]
    uid = output(*wsl, "id", "-u")
    command = [
        "wsl.exe",
        "-d",
        "Ubuntu",
        "-u",
        "root",
        "--",
        "python3",
        "-I",
        "perf/network.py",
        work.relative_to(ROOT).as_posix(),
        uid,
        *map(str, PROFILES[name]),
    ]
    with subprocess.Popen(
        command, text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE
    ) as proc:
        try:
            if name == "Localhost":
                data["archive"] = read(proc)
            port, cookie, kernel, qdisc = read(proc)
            base = f"http://127.0.0.1:{port}"
            for attempt in range(20):
                try:
                    socket.create_connection(("127.0.0.1", port), timeout=1).close()
                    break
                except OSError:
                    time.sleep(0.1)
            data["kernel"] = kernel
            data["network"][name] = {"qdisc": qdisc}
            for i in range(data["iterations"]):
                for scroll in (False, True):
                    ask(proc, str(scroll).lower())
                    context = browser.new_context(viewport=data["viewport"])
                    context.add_cookies([{"name": "session", "value": cookie, "url": base}])
                    try:
                        for cache in ("cold", "warm"):
                            print(name, i, scroll, cache, flush=True)
                            row = measure(context, base, scroll, proc)
                            row.update(
                                profile=name,
                                iteration=i,
                                mode="scroll" if scroll else "paged",
                                cache=cache,
                            )
                            data["runs"].append(row)
                            save()
                    finally:
                        context.close()
            data["network"][name]["stats"] = ask(proc, "tc")
            save()
        finally:
            proc.stdin.close()
            proc.wait(timeout=20)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--iterations", type=int, default=3)
    parser.add_argument("--dwell-ms", type=int, default=250, help="Pause after a visible page")
    parser.add_argument(
        "--out", type=Path, default=ROOT / "tmp" / time.strftime("perf-%Y%m%d-%H%M%S")
    )
    parser.add_argument("--profiles", nargs="+", choices=PROFILES, default=list(PROFILES))
    args = parser.parse_args()
    if args.iterations < 1 or args.dwell_ms < 0:
        parser.error("Use positive iterations and a nonnegative dwell time")
    CONFIG["dwell"] = args.dwell_ms
    os.chdir(ROOT)
    (ROOT / "tmp").mkdir(exist_ok=True)
    if args.out.exists() and any(args.out.iterdir()):
        raise FileExistsError(args.out)
    args.out.mkdir(parents=True, exist_ok=True)
    data = {
        "commit": output("git", "rev-parse", "HEAD"),
        "dirty": output("git", "status", "--short", "--", "src"),
        "started": datetime.datetime.now(datetime.UTC).isoformat(),
        "host": platform.platform(),
        "cpu": output(
            "powershell.exe", "-NoProfile", "-Command", "(Get-CimInstance Win32_Processor).Name"
        ),
        "threads": os.cpu_count(),
        "ram": int(
            output(
                "powershell.exe",
                "-NoProfile",
                "-Command",
                "(Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory",
            )
        ),
        "go": output("go", "version"),
        "node": output("node", "-v"),
        "python": platform.python_version(),
        "packages": {k: importlib.metadata.version(k) for k in ("playwright", "Pillow")},
        "viewport": {"width": 1280, "height": 900},
        "config": CONFIG,
        "profiles": PROFILES,
        "iterations": args.iterations,
        "network": {},
        "runs": [],
    }

    def save():
        (args.out / "raw.json").write_text(json.dumps(data, indent=1), encoding="utf8")

    with tempfile.TemporaryDirectory(dir=ROOT / "tmp") as tmp, sync_playwright() as pw:
        work = Path(tmp)
        data["fixtures"] = build(work)
        browser = pw.chromium.launch(
            channel="chrome", args=["--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"]
        )
        data["browser"] = browser.version
        try:
            for name in args.profiles:
                profile(browser, work, name, data, save)
        finally:
            browser.close()
    from report import report

    report(args.out)


if __name__ == "__main__":
    main()
