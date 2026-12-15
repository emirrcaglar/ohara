# Reader update · 15 December 2026

**The reader opens sooner on constrained links. Rapid navigation on the poor link got slower.** The average time to reach the next chapter improved on all four shaped links, but at the fastest reading pace, some of the wait moved to later pages. Keep the startup fixes. Treat the three-transfer limit as a tradeoff to revisit for people who skim chapters.

[Full comparison](report.md) · [Raw measurements](raw.json) · [Original findings](../baseline/findings.md) · [Same-day localhost control](control/report.md)

## What changed for the reader

Each row averages 12 journeys at a 250 ms dwell across both modes and both cache states. Results show the original baseline followed by commit `39d93f5`. Journey time runs from opening the reader through displaying the first page of the next chapter, including the scripted pauses. A stall is a sequential turn taking at least 250 ms.

|Network|First page, s|Chapter switch, s|Three-page burst, s|Stalls per 72 turns|Journey, s|
|---|---:|---:|---:|---:|---:|
|Localhost|0.20 → 0.26|0.06 → 0.07|0.16 → 0.16|0 → 0|2.67 → 2.77|
|LAN|0.34 → 0.29|0.13 → 0.11|0.16 → 0.16|0 → 0|2.89 → 2.85|
|Remote broadband|1.00 → 0.89|0.36 → 0.30|0.16 → 0.16|0 → 0|3.77 → 3.64|
|Mobile|3.26 → 2.09|1.11 → 0.84|0.17 → 0.23|5 → 5|7.06 → 5.59|
|Poor connection|11.79 → 7.22|4.63 → 4.34|1.75 → 3.18|21 → 34|23.63 → 22.39|

The largest gain was scroll startup. Across cold and warm visits it fell from 3.83 to 2.00 s on mobile and 14.64 to 7.70 s on the poor link. Poor-link paged journeys barely changed overall, from 21.85 to 21.61 s. Scroll journeys fell from 25.40 to 23.17 s. A reader who opens a chapter and immediately skips ahead may still encounter multiple seconds of delay.

## What the traces verify

- **Recovery.** Removing the duplicate CSS import kept the HTML font links and stopped the unnecessary recovery navigation in all 60 benchmark journeys. The [font probe](font-probe.json) checks simulated stylesheet failures. A separate functional test verifies recovery from a real missing versioned bundle.
- **Mode selection.** The preferences request now starts alongside reader navigation. The loader waits for the selected mode, with a five-second timeout and a usable default on failure. Each of the 30 scroll journeys started ten chapter-one image requests, down from 16. Across all modes there were four browser cancellations during rapid paged navigation and zero HTTP errors. The baseline recorded 126 cancellations and 94 requests without terminal events.
- **Page scheduling.** The visible page gets priority. The existing five-page lookahead and lookbehind now admit nearby transfers only while fewer than three are active. A user jump can start its target immediately even at capacity. Mounted scroll images retain their URLs. No new page cache, prefetch window, compression or quality changes were introduced.
- **Other traffic.** The avatar started after page one finished transferring in all 60 runs. Previously it started earlier in all 60. Its bytes still count. Chrome kept requesting the icon after an explicit external link was added, so Vite now embeds the original ICO in the document. This costs about 20 KiB of HTML and removed all standalone favicon requests. The measured LAN kernel traffic fell from 65.2 to 55.4 MB. All these changes were tested together, so that reduction cannot be attributed to the icon alone.

## How to interpret the timing differences

The Chrome patch version changed from 159.0.8154.58 to 159.0.8154.59. The unchanged Go benchmark took about 1.86 ms per operation in the new run versus 0.91 ms in the original. To check the localhost result, we repeated the old application on the same day using commit `470c858`, the same dependencies and Chrome build as the update. Its first page averaged 351 ms versus 260 ms for the update. The control journey averaged 2.86 s versus 2.77 s. These runs suggest environment variation matters. Only localhost had a same-day control.

The 2 Mbps link needs about 810 ms to deliver one average original even without loss. A 250 ms dwell can exhaust available pages. Opening sooner also leaves less time for neighboring images to arrive before the first input. The delayed avatar competes later in the chapter. These are plausible contributors to the observed stalls. The comparison does not establish how much each contributes.

In a [separate poor-link run with a three-second dwell](paced/report.md), all 24 sequential turns finished within 58 ms and the four bursts took 160–171 ms. Chapter changes still took 3.25–5.47 s. This is one pass per mode and cache state on the updated build only. It shows how strongly the pace affects the result. It cannot establish a gain over the old reader at that pace.

The next controlled comparison should vary the transfer limit alone at both paces, leaving preferences, avatar and font handling fixed. In particular, check whether allowing more transfers once the visible page is ready improves skimming without delaying the next visible page or increasing cancellations.

The original single-reader, synthetic-fixture and desktop-browser limitations still apply. Three repetitions per cell and 18 sequential turns make p95 and p99 sensitive to individual outliers. Compare the stall counts and full journey times as well as the first page.
