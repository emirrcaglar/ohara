# Rapid navigation · 15 December 2026

**The final build cut the average three-page burst from 3.18 s to 1.54 s on a poor connection and from 231 ms to 156 ms on mobile.** A burst means three advances 60 ms apart. We measure until the destination image is visible, decoded and has passed two frame callbacks. The burst includes the two gaps between inputs. After the last input, the corresponding waits fell from 3.06 to 1.41 s and from 104 to 32 ms.

[Final comparison](final/report.md) · [Final JSON](final/raw.json) · [Intermediate comparison](immediate/report.md) · [Intermediate JSON](immediate/raw.json) · [Previous reader](../reader-update/findings.md)

## Before and after

Each profile pools 12 journeys per build, three in each combination of mode and cache state. Values are means. The previous build is `39d93f5`, the final build is `60724ca`. Journey time includes all scripted pauses until the next chapter's first page appears. It excludes the subsequent wait for background traffic.

|Profile|Burst ms|First page ms|Chapter switch ms|Turns ≥250 ms out of 72|Journey s|
|---|---:|---:|---:|---:|---:|
|Localhost|163 → 155|260 → 147|69 → 56|0 → 0|2.77 → 2.60|
|LAN|162 → 155|290 → 235|109 → 100|0 → 0|2.85 → 2.74|
|Remote broadband|160 → 157|894 → 948|300 → 287|0 → 0|3.64 → 3.64|
|Mobile|231 → 156|2,089 → 2,039|839 → 875|5 → 5|5.59 → 5.56|
|Poor connection|3,182 → 1,537|7,220 → 7,448|4,340 → 4,514|34 → 28|22.39 → 19.90|

Poor-link bursts improved in both modes. Paged went from 3.10 to 1.71 s, scrolling from 3.27 to 1.36 s. Across both modes the median fell from 3.04 to 1.25 s and the worst observed burst fell from 5.35 to 3.22 s. The poor link can still stall. Mobile's worst burst fell from 533 to 171 ms. The faster three links already had the destination response available before every burst.

**Some timings increased.** First-page means rose by 54 ms on broadband and 228 ms on the poor link. Chapter switches rose by 36 ms on mobile and 174 ms on the poor link. The poor-link scroll switch averaged 4.92 s versus 4.23 s, while paged improved from 4.45 s to 4.11 s. Mobile sequential turns averaged 75 ms versus 67 ms. These differences are small relative to run-to-run variation in the constrained profiles, but the measurements cannot rule out a regression. All four shaped links retained faster average startup than the [original unoptimized reader](../baseline/report.md).

## Why the change helps

In the previous poor-link traces the destination was already downloading when each burst began. In all 12 journeys the sidebar avatar was also in flight. Debouncing input or restarting the image request would leave the reader waiting for data it had already asked for.

1. **Keep startup bounded.** While the visible page is pending, the scheduler still limits new neighboring work to three active transfers including that page. A jump can always admit its target. Both modes keep in-flight work when the reader changes direction.
2. **Use available time after the visible page arrives.** Once the current transfer finishes, up to five requests in the existing window can run concurrently. The five-page range on either side stays unchanged. On mobile the destination response was complete before 11 of 12 bursts, up from five. On the poor link it was complete twice, up from zero.
3. **Keep sidebar traffic out of active page turns.** On direct reader entry the avatar waits for the queue to drain and for 500 ms of quiet. Opening, focusing or pointing at the sidebar releases it immediately. The tradeoff is a longer placeholder on slow links during continuous navigation. The full original avatar was downloaded once in all 60 final journeys. Its transfer overlapped zero bursts at their start and zero chapter switches at their start. The harness explicitly waits for the avatar after recording reading timings so all its bytes count.

The intermediate build `a4de749` released the avatar as soon as the queue drained. It recorded faster poor-link bursts at 812 ms, but the avatar was still transferring at the start of every mobile and poor-link chapter switch. Its mobile chapter switches averaged 991 ms and its mobile journey averaged 5.63 s. The final build reduced that contention and brought the mobile switch mean closer to the previous reader. The experiments ran separately and packet timing varies. They cannot isolate the exact contribution of each change.

## What happens with more time to read?

In the [three-second dwell comparison](paced/report.md) on the poor link, the average burst fell from 164 to 154 ms. All four destinations were ready before the burst. Average chapter switching fell from 4.25 to 3.22 s. The overall journey shortened from 35.83 to 34.15 s.

One of 24 sequential turns took 1.37 s, compared with zero stalls previously. The other 23 were under 53 ms. In the [warm paged trace](paced/raw.json) page two started transferring at 3.07 s, the user advanced at 8.70 s and the response completed at 10.02 s. The avatar started later. Additional page transfers overlapped this request, but this sample cannot distinguish contention from loss recovery. One pass per mode and cache state is insufficient to establish an unchanged stall rate. Before widening the window further, test keeping three slots until the first turn and repeat with multiple loss seeds.

## Checks and limits

Both candidate builds completed the same 60 journeys using the original fixture hashes and Chrome 159.0.8154.59. The final run recorded 60 first-image paint samples, ten chapter-one page starts per visit, zero recovery reloads, zero standalone favicon requests, no HTTP failures and three browser cancellations. Completed nonempty page body sizes matched the fixture originals. No custom cache, additional lookahead, compression or image transformation was introduced.

The final matrix ran the two constrained profiles first. The unchanged extraction benchmark ran faster on this machine than in the prior reader run. Small differences on fast links should be treated cautiously. This test covers one desktop Chrome reader, two ten-page archives and a forward burst near the chapter end. Functional checks also covered a reversal and a narrow scroll viewport. The results do not establish latency for arbitrary long jumps, physical phones or concurrent readers.
