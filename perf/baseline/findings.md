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

**Important limitation.** External DNS was blocked to keep traffic local. Every navigation went through Ohara's stale-bundle recovery URL once. An unavailable Google Fonts import in the main stylesheet is a plausible trigger given the error handler in `src/frontend/index.html`. The trigger has not been isolated experimentally. Startup numbers include that extra navigation. Treat them as estimates for this offline-font environment. Switching and turns stay within the final SPA document.

## Investigations ranked by evidence and reader impact

1. **Trace delivery order on constrained links.** On poor cold paged visits, an average of 3.7 later pages finished before the first. The first image transfer ended at 9.92 s, leaving about 44 ms until the visibility and frame checks completed. Chrome Element Timing independently placed the render at 9.98 s. The cold rapid burst averaged 1.05 s paged and 2.81 s scrolling, including 120 ms of scripted spacing. Each chapter switch started another group of image transfers. Test how contention, loss recovery and actual reading pace contribute using longer chapters and more repetitions. These profiles vary several network parameters together, so they cannot isolate loss from rate or RTT.
2. **Investigate the transition into scroll mode.** Every scroll journey started 16 chapter-one page requests for ten distinct URLs. The first six match the existing paged window in `useReaderPageLoading.ts`. The preferences store starts with scrolling off until the preferences request resolves. When it turns on, the mounted images in `ReaderView.vue` request those originals again. This sequence fits the observed cancellations and duplicate transfers. On cold localhost the browser received 3,167 KiB of page responses versus 1,979 KiB paged, about 60% extra. On slower links some first attempts were aborted. Verify the timing of preference arrival relative to page starts before assigning a causal share of the scroll delay.
3. **Separate startup recovery and unrelated assets.** The extra navigation consumed about 2.16 s before the final document on cold poor paged visits. The avatar transferred about 759 KiB in that group, nearly four average pages. Repeated favicon transfers also appeared, especially on faster links. Compare a controlled successful font response to the unavailable-font case and trace the browser's request priorities. These transfers overlap, so their costs cannot simply be added.
4. **Validate cache behavior and tail stability.** The warm revisit reused the same context. The SPA fallback in `src/backend/ui/file.go` sends a cache-clearing header. Cold and warm localhost paged visits both transferred 1,979 KiB for chapter one. Warm poor scroll visits averaged 15.66 s versus 13.62 s cold. Three samples with variable loss cannot establish a warm-cache penalty. Repeat with more iterations and distinguish direct entry from in-app navigation.

## What the baseline does not implicate

The five archive benchmark repetitions averaged 0.905 ± 0.031 ms per open, sort, extract and close. Across measured journeys, the Go process consumed at most 90 ms of CPU per journey and its largest end-of-journey RSS was about 20.5 MiB. These are single-reader samples with a small warm archive. They provide little evidence for prioritizing archive or server CPU work. Sustained concurrency, peak memory and cold disks remain unmeasured.

Chrome recorded 3,064 same-origin request starts, 126 browser cancellations and zero confirmed non-cancellation failures. Another 94 requests had no terminal event across document replacement. They are unresolved and byte totals can undercount interrupted transfers. Partial chapter totals can also reflect pages skipped during the rapid burst. The network counters recorded 261 drops on mobile and 1,099 on the poor link. TCP recovery makes those distinct from HTTP failures.

No production code, image processing, caching or prefetch behavior changed.
