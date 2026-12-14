# Ohara reading performance · 14 December 2026

**The largest observed delays were waiting for images on constrained networks.** Median sequential turns were usually quick even on a poor connection, but 21 of 72 turns there took at least 250 ms. In all 21 cases the requested image finished transferring during the wait. The same happened for all five such turns on mobile. None of 216 turns on the three faster links crossed that threshold.

[Full measurements and variance](report.md) · [Raw observations](raw.json) · [Method and rerun instructions](../README.md)

At commit `b62c53c`, 60 journeys covered five links, two modes and two cache states with three repetitions each. Each journey included six measured sequential turns, a rapid three-page advance and a chapter change. The synthetic chapter contains about 1.93 MiB of original JPEGs. All runs used desktop Chrome and the regular server router.

## Cold visit results

First-page and switch figures are means in seconds. Sequential turns show p50 / p95 / p99 in milliseconds. There are only 18 observations per turn cell, so both tail percentiles select the single slowest turn. These are exploratory samples.

|Link|First paged|First scroll|Paged turns|Scroll turns|Switch paged|Switch scroll|
|---|---:|---:|---:|---:|---:|---:|
|Localhost|0.21|0.20|27 / 52 / 52|31 / 39 / 39|0.06|0.05|
|LAN|0.32|0.39|27 / 49 / 49|32 / 39 / 39|0.14|0.12|
|Remote broadband|1.08|1.10|31 / 52 / 52|33 / 44 / 44|0.36|0.36|
|Mobile|2.83|4.20|47 / 863 / 863|32 / 826 / 826|1.08|0.99|
|Poor connection|9.96|13.62|32 / 4647 / 4647|31 / 2543 / 2543|4.40|3.76|

**Important limitation.** External DNS was blocked to keep traffic local. Every initial navigation went through Ohara's stale-bundle recovery URL once. A [follow-up experiment](font-probe.json) reproduced this by failing the Google Fonts import inside the main stylesheet. Treat startup numbers as estimates for this offline-font environment. Switching and turns stay within the final SPA document.

## What to change first · 15 December follow-up

The best first fixes are the two reproducible sources of duplicate work. The largest remaining user problem is competition for the link. Test each change separately against the same fixture before combining them. The numbers below describe the original code. No proposed improvement has been measured yet.

### 1. Keep optional fonts from reloading the whole reader

In 16 controlled LAN visits, Chrome reported a load error on the local bundled CSS when its external import failed. The recovery handler in `src/frontend/index.html` treats an error on an asset under `/assets/` as a stale deployment. The second navigation repeats startup even though the bundle exists.

|Google Fonts CSS import|HTML font links|Visits with recovery|
|---|---|---:|
|Available|Available|0 of 4|
|Available|Failed|0 of 4|
|Failed|Available|4 of 4|
|Failed|Failed|4 of 4|

Remove the redundant Space Grotesk import from `src/frontend/src/assets/main.css` and keep one HTML stylesheet link covering the required weights, with system fallbacks. Preserve the existing retry for a missing application bundle. Verify typography with fonts available and unavailable, zero recovery navigations during a font outage, and one bounded retry when a versioned app asset really is missing. The poor cold paged run spent 2.16 s on average before the replacement document started. Some work in that interval is necessary on any first visit, so 2.16 s is not a predicted saving.

### 2. Resolve the reading mode before starting mode-specific requests

The request sequence was identical in all 60 visits. Six image requests started before the preferences request even began. The immediate watcher in `useReaderPageLoading.ts` acts on the default paged state. Only later does `useReaderSetup.ts` request preferences on mount. For all 30 saved scroll visits the first six URLs were requested again. The second chapter, with preferences already resolved, started six requests in both modes.

Start the existing preferences request as soon as authentication permits, concurrently with reader setup. Keep the reader shell visible. Let exactly one loader start when the mode is known. Handle timeout and error with a bounded fallback to paged mode. The current store leaves `hasLoaded` false on failure, so gating on that flag alone can strand the reader. Confirm direct URLs, resumed nonzero pages, right-to-left reading and failures. Target ten unique chapter-one starts with no duplicate starts. Check first paint in paged mode too, since serializing preferences ahead of images could add a round trip.

### 3. Give the visible page the link first

On the poor link 21 of 72 turns stalled for at least 250 ms. Those stalls had a median of 1.53 s. Only 1.75% of their combined duration elapsed after the image readiness check. That interval includes decode and frame checks. The earlier interval includes networking and browser scheduling. Every stalled turn overlapped its target transfer. The median poor-link chapter change across both modes and cache states took 4.01 s, even without a document reload.

An average original is about 202 kB. At 2 Mbps its payload alone needs about 0.81 s on an otherwise idle link, before loss or latency. Six simultaneous originals require nearly five seconds of shared capacity. The 250 ms reading pace cannot be sustained indefinitely on that link. The practical goal is to get the page the reader chose on screen first.

Paged mode already marks the current fetch high priority. Test delaying the existing offscreen work until the visible image has arrived, then limiting concurrent background transfers. In scroll mode check eager loading and browser priority on the visible image. Preserve a request already in flight when it becomes visible. Avoid adding a second fetch, custom cache, additional lookahead or lower-quality images. Compare time to the first completed visible response, number of later pages finishing first, chapter switch latency and stalls at both 250 ms and a more leisurely 3 s dwell. Reject changes that simply move the wait to the next turn.

### 4. Measure secondary traffic before changing it

The sidebar avatar is about 759 KiB, equivalent to roughly 3.1 s of capacity at 2 Mbps. Check whether its transfer overlaps page one, then test assigning the avatar lower priority. Inspect the repeated favicon requests during route changes. Neither transfer's size establishes an equivalent delay. Keep this below reader-specific work.

For each candidate, compare identical font conditions, browser versions, profiles and fixture hashes. Keep the original baseline intact and record a separate post-font-fix reference before evaluating loader changes. Use more repetitions for tail decisions and report counts of turns over 250 ms alongside percentiles. The initial sample cannot reliably separate p95 from p99.

## Interpreting the remaining measurements

On poor cold paged visits, an average of 3.7 later images finished before page one. The first image response ended at 9.92 s, leaving about 44 ms until the visibility and frame checks completed. Chrome independently recorded image presentation at 9.98 s. The cold rapid burst averaged 1.05 s paged and 2.81 s scrolling, including 120 ms of scripted spacing. These profiles vary loss, bandwidth and RTT together.

On cold localhost the browser received 3,167 KiB of chapter-one page responses in scroll mode versus 1,979 KiB paged, about 60% extra. On slower links Chrome canceled many first attempts. A duplicate request start does not always mean a full duplicate transfer.

The warm revisit reused the same browser context. The SPA fallback in `src/backend/ui/file.go` sends a cache-clearing header. Cold and warm localhost paged visits both transferred 1,979 KiB for chapter one. Warm poor scroll visits averaged 15.66 s versus 13.62 s cold. Three samples with variable loss cannot establish a warm-cache penalty. Distinguish direct entry from in-app navigation before drawing conclusions about caching.

## What the baseline does not implicate

The five archive benchmark repetitions averaged 0.905 ± 0.031 ms per open, sort, extract and close. Across measured journeys, the Go process consumed at most 90 ms of CPU per journey and its largest end-of-journey RSS was about 20.5 MiB. These are single-reader samples with a small warm archive. They provide little evidence for prioritizing archive or server CPU work. Sustained concurrency, peak memory and cold disks remain unmeasured.

Chrome recorded 3,064 same-origin request starts, 126 browser cancellations and zero confirmed non-cancellation failures. Another 94 requests had no terminal event across document replacement. They are unresolved and byte totals can undercount interrupted transfers. Partial chapter totals can also reflect pages skipped during the rapid burst. The network counters recorded 261 drops on mobile and 1,099 on the poor link. TCP recovery makes those distinct from HTTP failures.

No production code, image processing, caching or prefetch behavior changed.
