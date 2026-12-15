"""Offline aggregation. No browser dependencies."""

import argparse
import json
import math
import re
from pathlib import Path
from statistics import mean, median, stdev


def quantile(xs, q):
    return sorted(xs)[math.ceil(q * len(xs)) - 1]


def spread(xs):
    return f"{mean(xs):.1f} ± {stdev(xs):.1f}" if len(xs) > 1 else f"{xs[0]:.1f}"


def group(data):
    groups = {}
    for r in data["runs"]:
        key = (r["profile"], r["mode"], r["cache"])
        groups.setdefault(key, []).append(r)
    return groups


def values(rows, kind):
    return [
        e["ms"] + (r["reloadMs"] if kind == "first" else 0)
        for r in rows
        for e in r["events"]
        if e["kind"] == kind
    ]


def traffic(r):
    seen = set()
    dup = redundant = failed = canceled = 0
    chapters = [0, 0]
    for a in r["requests"]:
        path = a["path"]
        size = a["bytes"]
        match = re.match(r"/api/manga/([12])/page/", path)
        if match:
            chapters[int(match[1]) - 1] += size
        if a.get("canceled"):
            canceled += 1
        elif "error" in a or a.get("status", 0) >= 400:
            failed += 1
        if a["method"] == "GET" and size:
            if path in seen:
                dup += 1
                redundant += size
            seen.add(path)
    return [*chapters, sum(a["bytes"] for a in r["requests"]), dup, redundant, failed, canceled]


def diagnostics(row):
    requests = row["requests"]
    pages = [a["path"] for a in requests if a["path"].startswith("/api/manga/1/page/")]
    first = row["events"][0]
    # Scroll mode can abandon the initial fetch and start a second image request.
    completed = [
        end
        for path, _, _, end, _, _ in row["resources"]
        if path == "/api/manga/1/page/0" and end <= first["end"]
    ]
    return [
        row["reloadMs"],
        max(completed) + row["reloadMs"] if completed else None,
        first["end"] - max(completed) if completed else None,
        len(pages) - len(set(pages)),
        sum(a["bytes"] for a in requests if a["path"].startswith("/assets/pfp-")) / 1024,
        sum(a["bytes"] for a in requests if a["path"] == "/favicon.ico") / 1024,
        sum("end" not in a and "error" not in a for a in requests),
    ]


def delivery(rows):
    """Match slow turns to completed image transfers in the same document."""
    earlier = slow = waiting = total = 0
    for r in rows:
        finishes = {}
        for path, _, _, end, _, body in r["resources"]:
            match = re.fullmatch(r"/api/manga/1/page/(\d+)", path)
            if match and body:
                finishes[int(match[1])] = end
        if 0 in finishes:
            earlier += sum(t < finishes[0] for t in finishes.values())
        for e in r["events"]:
            if e["kind"] != "turn":
                continue
            total += 1
            if e["ms"] >= 250:
                slow += 1
                if e["start"] < finishes.get(e["n"], 0) <= e["end"]:
                    waiting += 1
    return earlier / len(rows), slow, waiting, total


def journey_summary(rows):
    elapsed = [r["reloadMs"] + r["events"][-1]["end"] for r in rows]
    turns = values(rows, "turn")
    return [
        f"{mean(elapsed)/1000:.2f}",
        *(str(round(mean(values(rows, k)))) for k in ("first", "turn", "rapid", "switch")),
        f"{sum(t >= 250 for t in turns)}/{len(turns)}",
        str(round(mean(traffic(r)[2] for r in rows)/1024)),
    ]


def burst_summary(rows):
    bursts = []
    final_wait = []
    ready = 0
    avatar_overlap = 0
    for row in rows:
        event = next(e for e in row["events"] if e["kind"] == "rapid")
        bursts.append(event["ms"])
        final_wait.append(event["lastInputMs"])
        target = f"/api/manga/{event['chapter']}/page/{event['n']}"
        ready += any(
            path == target and body > 0 and end <= event["start"]
            for path, _, _, end, _, body in row["resources"]
        )
        avatar_overlap += any(
            path.startswith("/assets/pfp-") and size > 0 and start < event["start"] < end
            for path, start, _, end, size, _ in row["resources"]
        )
    return [
        str(len(rows)),
        spread(bursts),
        f"{median(bursts):.1f}",
        f"{max(bursts):.1f}",
        spread(final_wait),
        str(ready),
        str(avatar_overlap),
    ]


def report(directory, previous=None):
    d = json.loads((directory / "raw.json").read_text(encoding="utf8"))
    groups = group(d)
    lines = [
        "# Ohara reader benchmark",
        "",
        f"Commit `{d['commit']}` · {d['started']} · {len(d['runs'])} journeys",
        f"{d['host']} · WSL {d['kernel']} · {d['cpu']} · {d['threads']} threads · {d['ram'] / 2**30:.1f} GiB",
        f"Chrome {d['browser']} · Node {d['node']} · {d['go']} · Python {d['python']}",
        f"Page dwell {d['config']['dwell']} ms · burst interval {d['config']['interval']} ms",
        "",
        "## Reader latency in milliseconds",
        "",
        (
            "First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. "
            "Nearest-rank p95 and p99 both select the maximum below 20 observations."
        ),
        "",
        "|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for key, rows in groups.items():
        turns = values(rows, "turn")
        stats = [
            len(rows),
            spread(values(rows, "first")),
            len(turns),
            *[round(quantile(turns, q), 1) for q in (0.5, 0.95, 0.99)],
            spread(turns),
            spread(values(rows, "rapid")),
            spread(values(rows, "switch")),
        ]
        lines.append("|" + " / ".join(key) + "|" + "|".join(map(str, stats)) + "|")
    lines += [
        "",
        "## Traffic and server cost",
        "",
        (
            "Per-journey means in KiB, including HTTP response overhead where Chrome reports it. "
            "Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. "
            "Repeat GETs count identical URLs with nonzero transfer after the first transfer. "
            "Failures and browser cancellations are totals."
        ),
        "",
        "|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for key, rows in groups.items():
        cols = list(zip(*map(traffic, rows)))
        stats = [round(mean(cols[i]) / (1 if i == 3 else 1024), 1) for i in range(5)]
        stats += [
            sum(cols[5]),
            sum(cols[6]),
            spread([r["after"]["cpuMs"] - r["before"]["cpuMs"] for r in rows]),
            spread([r["after"]["rss"] / 2**20 for r in rows]),
        ]
        lines.append("|" + " / ".join(key) + "|" + "|".join(map(str, stats)) + "|")
    lines += [
        "",
        "## Browser rendering",
        "",
        (
            "Element Timing reports first-image render time from initial navigation including reload. "
            "Only entries with positive load and render times count. Last column covers the visible "
            "image readiness check through decode and two animation frames for sequential turns."
        ),
        "",
        "|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|",
        "|---|---:|---:|---:|",
    ]
    for key, rows in groups.items():
        paints = []
        for r in rows:
            valid = [t for label, t, load in r["paints"] if label == "1:Page 1" and t and load]
            if valid:
                paints.append(max(valid) + r["reloadMs"])
        frames = [e["end"] - e["ready"] for r in rows for e in r["events"] if e["kind"] == "turn"]
        lines.append(
            f"|{' / '.join(key)}|{len(paints)}|{spread(paints) if paints else 'n/a'}|{spread(frames)}|"
        )
    lines += [
        "",
        "## Startup and duplicate requests",
        "",
        (
            "Means per journey. Reload covers initial navigation until the final document starts. "
            "Page 1 end uses the last matching Resource Timing completion before the visible frame check. "
            "Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. "
            "Unknown counts requests without a completion or error event."
        ),
        "",
        "|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|",
        "|---|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for key, rows in groups.items():
        stats = []
        for column in zip(*map(diagnostics, rows)):
            numbers = [x for x in column if x is not None]
            stats.append(f"{mean(numbers):.1f}" if numbers else "n/a")
        lines.append("|" + " / ".join(key) + "|" + "|".join(stats) + "|")
    lines += [
        "",
        "## Delivery order and stalls",
        "",
        (
            "Later pages counts how many chapter-one images on average completed before page one. "
            "Only the last nonempty response per page counts. A slow turn takes at least "
            "250 ms. Overlap means the target response ended during that slow turn."
        ),
        "",
        "|Profile / mode / cache|Later pages|Slow turns / total|Overlap|",
        "|---|---:|---:|---:|",
    ]
    for key, rows in groups.items():
        earlier, slow, waiting, total = delivery(rows)
        lines.append(f"|{' / '.join(key)}|{earlier:.1f}|{slow} / {total}|{waiting}|")
    lines += [
        "",
        "## Network verification",
        "",
        (
            "Configured RTT, shared rate and packet loss with final kernel counters. "
            "The unshaped loopback has no queue counters."
        ),
        "",
    ]
    for name, network in d["network"].items():
        rtt, rate, loss = d["profiles"][name]
        lines += [
            f"**{name}** · {rtt} ms added · {str(rate) + ' Mbps' if rate else 'unlimited'} · {loss}% loss",
            "",
            "```",
            network.get("stats", "Incomplete").strip(),
            "```",
            "",
        ]
    if "archive" in d:
        times = [int(x) / 1e3 for x in re.findall(r"(\d+) ns/op", d["archive"])]
        lines += [
            "",
            "## CBZ extraction",
            "",
            f"Open, sort, inflate one rotating page and close took {spread(times)} µs/op.",
            "",
            "```",
            d["archive"].strip(),
            "```",
        ]
    if previous:
        old = json.loads(previous.read_text(encoding="utf8"))
        for k in ("fixtures", "profiles", "config", "viewport"):
            if old[k] != d[k]:
                raise ValueError(f"Incompatible {k}")
        ref = group(old)
        lines += [
            "",
            "## Journey comparison",
            "",
            f"Previous Chrome {old['browser']} at `{old['commit']}`. Current Chrome {d['browser']}.",
            "Means across matched modes and visits. Journey includes scripted pauses through the first visible page of the next chapter. Traffic includes the settling period. Stalls are sequential turns of at least 250 ms.",
            "",
            "|Profile|Run|Journeys|Journey s|First ms|Turn ms|Burst ms|Switch ms|Stalls|KiB|",
            "|---|---|---:|---:|---:|---:|---:|---:|---:|---:|",
        ]
        burst_lines = [
            "",
            "## Rapid navigation",
            "",
            "Burst includes input spacing. Final wait starts after the last advance. "
            "Times are in ms with sample SD. Ready counts journeys where the destination "
            "response finished before the burst. Avatar active counts transfers in progress "
            "when the burst began. Neither count measures image presentation.",
            "",
            "|Profile|Run|Bursts|Mean ± SD|Median|Worst|Final wait ± SD|Ready|Avatar active|",
            "|---|---|---:|---:|---:|---:|---:|---:|---:|",
        ]
        for name in d["profiles"]:
            keys = [k for k in groups if k in ref and k[0] == name]
            if not keys:
                continue
            for label, source in (("Previous", ref), ("Current", groups)):
                rows = [r for k in keys for r in source[k]]
                lines.append(f"|{name}|{label}|{len(rows)}|" + "|".join(journey_summary(rows)) + "|")
                burst_lines.append(f"|{name}|{label}|" + "|".join(burst_summary(rows)) + "|")
        lines += burst_lines
        lines += [
            "",
            "## Median change in ms versus " + old["commit"],
            "",
            "Positive means slower. Check browser, machine and sample counts before attribution.",
            "",
            "|Group|First|Turn|Burst|Switch|",
            "|---|---:|---:|---:|---:|",
        ]
        for key, rows in groups.items():
            if key in ref:
                delta = [
                    median(values(rows, k)) - median(values(ref[key], k))
                    for k in ("first", "turn", "rapid", "switch")
                ]
                lines.append(
                    "|" + " / ".join(key) + "|" + "|".join(f"{v:+.1f}" for v in delta) + "|"
                )
    if (directory / "findings.md").exists():
        lines[2:2] = ["[Interpretation and ranked investigations](findings.md)", ""]
    content = "\n".join(line.rstrip() for line in "\n".join(lines).splitlines())
    (directory / "report.md").write_text(content + "\n", encoding="utf8")
    print(directory / "report.md")


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("directory", type=Path)
    p.add_argument("--compare", type=Path)
    args = p.parse_args()
    report(args.directory, args.compare)
