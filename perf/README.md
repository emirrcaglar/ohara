# Benchmark the Ohara reader

From the repository root on Windows 11, after setup, run

```powershell
.\perf\benchmark.ps1
```

The default creates a new timestamped directory under `tmp`, prints its location, checkpoints `raw.json` after each journey and writes `report.md`. An exception exits nonzero. Treat incomplete runs as diagnostic data. The checked-in [findings](baseline/findings.md), [baseline](baseline/report.md) and [raw data](baseline/raw.json) are separate from new runs.

See the [reader update results](reader-update/findings.md) for the first comparison, including the slower rapid jumps on constrained connections.

See the [rapid navigation follow-up](rapid-navigation/findings.md) for the next comparison. A burst advances three pages at 60 ms intervals. Burst time includes both intervals. Final wait measures from the last input to the visible destination. The comparison also counts destination responses completed before the first input and overlapping avatar transfers.

To regenerate the two rapid navigation reports from saved data, run

```powershell
python -B perf/report.py perf/rapid-navigation/immediate --compare perf/reader-update/raw.json
python -B perf/report.py perf/rapid-navigation/final --compare perf/reader-update/raw.json
```

## One-time setup

Use a trusted checkout. The harness invokes a short privileged network setup in the WSL distribution named Ubuntu. It needs WSL2 with localhost forwarding, a non-root default account, Linux Python 3.12+ with os.unshare, iproute2 with netem seed support, ethtool and kernel netem support. The baseline used Python 3.14 in Ubuntu. On Windows install Python 3.14, Git, Node 24, Go 1.24.4 or newer and Google Chrome stable. The host needs access to the dependency registries for initial installs.

```powershell
wsl -d Ubuntu -- sh -c 'python3 -V && tc -V && ethtool --version'
```

The wrapper creates an isolated Python environment in `tmp/reader-perf-env`, installs the pinned requirements and runs npm ci if Vite is missing. Use `npm ci --prefix src/frontend` after lockfile changes. With dependencies already installed, `python -B perf/run.py` also works. Playwright launches the installed Chrome channel. No browser download, production database, credentials, running Ohara instance or real manga files are needed.

## Compare revisions

Use the same machine, power settings, versions, fixture hashes and idle workload. Avoid simultaneous runs. Start a new output directory for each checkout. For example

```powershell
.\perf\benchmark.ps1 --out tmp/candidate
python -B perf/report.py tmp/candidate --compare perf/baseline/raw.json
```

The second command regenerates the candidate Markdown with matched median differences. It requires identical fixtures, viewport, network definitions and journey configuration. Check the environment, source status and matched cells before attributing differences to code. Rerun noisy changes. For a quick smoke test append `--profiles Localhost --iterations 1` to the run command. Increase iterations for tail analysis. At three iterations each cell contains only 18 sequential inputs and three chapter transitions.

## Additional reader checks

After setup, run the functional checks and the slower-paced scenario separately.

```powershell
tmp/reader-perf-env/Scripts/python.exe -B perf/reader_checks.py
.\perf\benchmark.ps1 --profiles "Poor connection" --iterations 1 --dwell-ms 3000
```

The functional checks exercise a resumed page, right-to-left navigation, a narrow scroll viewport, a burst followed by a reversal, sidebar focus while a page transfer is held, failed and unresponsive preferences, and one missing JavaScript bundle. They intercept requests and are excluded from timings. The second command changes the pause between sequential inputs and before each burst and chapter switch. The burst interval remains 60 ms. Compare only like-for-like dwell times when testing code revisions.

## Reproduce the font failure experiment

After the first benchmark run, execute `tmp/reader-perf-env/Scripts/python.exe -B perf/font_probe.py` from the repository root. See `tmp/font-probe.json` for the new observations and [the saved diagnostic](baseline/font-probe.json) for the original observations. The probe uses the same LAN setup and runs four combinations of stylesheet availability in each of four browser passes. Playwright answers Google Fonts CSS requests locally with either an empty successful stylesheet or a simulated DNS failure. It records asset errors and recovery navigations. Routing changes browser cache behavior, so use this probe only to identify the trigger. The cold and warm labels indicate pass order here. The updated reader should record `importRequested=false` and zero reloads throughout. The old import used semicolon-separated weights, unlike the remaining HTML links.

## What runs

- The runner copies the backend module sources to a temporary build tree, builds Vite directly into the copied embed directory, and cross-compiles the Go fixture host and benchmark for Linux. It uses the normal authenticated router, SQLite, archive reader and SPA. No server CLI, scanner, LAN-specific library, upload pipeline, TLS or reverse proxy is involved. The LAN label describes the network.
- Two synthetic CBZs each hold ten distinct grayscale 1200 × 1800 JPEGs with deterministic panel lines. The JPEG encoder uses quality 92 only to create the originals. No images are transformed during serving. JSON includes per-page sizes and ZIP SHA-256. Archive timings cover five Go benchmark repetitions, including open, index, natural sort, inflate one rotating entry to discard, and close. OS caches may be warm.
- For each profile the Linux helper binds a random loopback port before creating a fresh network namespace. It configures only the new namespace's loopback, sets MTU 1500 and disables segmentation and receive offload. It drops root privileges before copying or running benchmark binaries. One relay connection per browser TCP connection goes to the server over that loopback. The isolated qdisc sees both directions, including ACKs. Half the requested RTT applies per direction and bandwidth is shared. HTTP bytes exclude TCP retransmissions. The browser-to-relay hop and Windows scheduling add overhead even on localhost.
- The five profiles use added RTT in ms, Mbps and per-packet loss percent of 0/unlimited/0, 5/100/0, 50/50/0, 100/10/0.5 and 200/2/2. Seed 827 fixes the loss generator, while packet scheduling varies. Check the actual qdisc and packet counters under `network`. No host interface is changed. Closing the control pipe ends the helper and disposes of its namespace, database and temporary files. The runner closes browser contexts and the browser in finally blocks.
- Each profile has three repetitions per desktop mode at 1280 × 900. Each cold journey opens a fresh browser context with a fixture session. Warm repeats the same URL in a new tab in that context. This tests the application's real HTTP cache semantics. The SPA fallback sends Clear-Site-Data for cache, so a warm visit does not guarantee cache hits. The server and filesystem stay warm. Mobile refers to link conditions only.
- External DNS resolution is disabled in the test browser to exclude internet traffic. Google Fonts are unavailable. A failed CSS import can trigger Ohara's stale-bundle recovery. The harness retains that behavior and accounts for time across documents. Only same-origin requests enter the HTTP ledger. Check `reloadMs` and paths containing `__ohara_reload` before comparing to a deployment with reachable fonts.
- The script navigates directly to the authenticated first page, advances six times with 250 ms dwell, sends three more advances 60 ms apart without waiting for intermediate images, then switches to the second chapter. It dispatches ArrowRight or scrolls the actual page container into view. Chapter changes use the next button or four wheel events at the bottom. Burst time includes input spacing. The final-input delay is also stored. This scripted pace stresses loading and excludes device input latency.
- Timing starts at navigation or synthetic input. The visible target must be the expected chapter and page, hit-testable, loaded and decoded. The main latency includes two animation frames as a conservative presentation proxy. Element Timing independently records Chrome's image rendering timestamps where available. Offscreen scroll images may render before navigation, so their original paint is unsuitable for turn latency. Neither measure includes physical display response. The observer adds only the elementtiming attribute in the test tab.
- CPU is the change in Go process user plus system CPU time from Linux /proc, in clock ticks converted to ms. RSS is sampled at journey boundaries, not a peak. These include background page transfers through a minimum 650 ms settling period and exclude the relay and browser. From commit `60724ca`, the harness also waits for the deferred sidebar avatar before settling, after all reading timestamps are recorded. This can increase total run time. Requests canceled by Chrome may have partial or unreported bytes. Repeated URLs are candidates for investigation, not proof of wasted work.

## Raw format

`runs` holds one object per profile, iteration, mode and cache state. CDP request timestamps are monotonic seconds. `bytes` uses encodedDataLength, with partial data events on interrupted loads. `superseded` marks requests outstanding at document replacement or from another loader. A missing end and error means the completion is unknown. Resource Timing tuples hold path, start, response start, response end, transfer bytes and encoded body bytes. Paint tuples hold chapter/page label, render time and load time. Browser times are milliseconds relative to the final document. Add reloadMs to first-page timestamps for initial navigation. Events include start, ready, decoded, end and elapsed ms. CPU and RSS snapshots include monotonic seconds.

## Scope

The existing Go handler and router tests cover chapter membership, routes, authentication and LAN behavior. They do not measure presentation. No frontend spec files were present. Commit e7d006a removed custom page caching and compression. Commit 6fcecdc added the current nearby-page loading behavior. Chapter navigation and scroll behavior changed in bfa7021 and 9b00ac1. The suite leaves these paths intact. It measures one reader, so concurrency limits, physical phones, long or unusually large chapters, cold disk performance and internet font delivery remain untested.
