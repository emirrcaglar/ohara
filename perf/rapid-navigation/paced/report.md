# Ohara reader benchmark

Commit `60724cae9450207ed754c6f1af3c63754aaf38dd` · 2026-12-15T00:52:48.943025+00:00 · 4 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 3000 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|1|7180.5|6|41|44.6|44.6|36.1 ± 11.3|148.7|2815.9|
|Poor connection / paged / warm|1|5685.9|6|42.3|1367.6|1367.6|263.1 ± 541.2|154.5|5015.0|
|Poor connection / scroll / cold|1|6464.6|6|31.9|34.8|34.8|31.2 ± 3.4|155.3|2845.3|
|Poor connection / scroll / warm|1|5390.6|6|26.1|33.3|33.3|28.5 ± 3.5|157.0|2201.3|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|1979.1|1188.9|4217.8|0.0|0.0|0|0|30.0|16.0|
|Poor connection / paged / warm|1979.1|1188.9|4217.8|0.0|0.0|0|0|50.0|17.7|
|Poor connection / scroll / cold|1979.1|1188.9|4217.8|0.0|0.0|0|0|40.0|18.4|
|Poor connection / scroll / warm|1979.1|1188.9|4217.8|0.0|0.0|0|0|50.0|19.0|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Poor connection / paged / cold|1|7200.0|28.3 ± 7.7|
|Poor connection / paged / warm|1|5704.0|31.5 ± 3.8|
|Poor connection / scroll / cold|1|6468.0|30.9 ± 3.4|
|Poor connection / scroll / warm|1|5392.0|28.2 ± 3.5|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|0.0|7130.9|49.6|0.0|759.0|0.0|0.0|
|Poor connection / paged / warm|0.0|5636.3|49.6|0.0|759.0|0.0|0.0|
|Poor connection / scroll / cold|0.0|6426.0|38.6|0.0|759.0|0.0|0.0|
|Poor connection / scroll / warm|0.0|5347.7|42.9|0.0|759.0|0.0|0.0|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Poor connection / paged / cold|0.0|0 / 6|0|
|Poor connection / paged / warm|0.0|1 / 6|1|
|Poor connection / scroll / cold|1.0|0 / 6|0|
|Poor connection / scroll / warm|0.0|0 / 6|0|

## Network verification

Configured RTT, shared rate and packet loss with final kernel counters. The unshaped loopback has no queue counters.

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 800c: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 18730756 bytes 19996 pkt (dropped 313, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```


## Journey comparison

Previous Chrome 159.0.8154.59 at `39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b`. Current Chrome 159.0.8154.59.
Means across matched modes and visits. Journey includes scripted pauses through the first visible page of the next chapter. Traffic includes the settling period. Stalls are sequential turns of at least 250 ms.

|Profile|Run|Journeys|Journey s|First ms|Turn ms|Burst ms|Switch ms|Stalls|KiB|
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
|Poor connection|Previous|4|35.83|7146|37|164|4249|0/24|4218|
|Poor connection|Current|4|34.15|6180|90|154|3219|1/24|4218|

## Rapid navigation

Burst includes input spacing. Final wait starts after the last advance. Times are in ms with sample SD. Ready counts journeys where the destination response finished before the burst. Avatar active counts transfers in progress when the burst began. Neither count measures image presentation.

|Profile|Run|Bursts|Mean ± SD|Median|Worst|Final wait ± SD|Ready|Avatar active|
|---|---|---:|---:|---:|---:|---:|---:|---:|
|Poor connection|Previous|4|164.2 ± 4.9|162.7|171.0|39.4 ± 4.7|4|0|
|Poor connection|Current|4|153.9 ± 3.6|154.9|157.0|29.7 ± 3.7|4|0|

## Median change in ms versus 39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b

Positive means slower. Check browser, machine and sample counts before attribution.

|Group|First|Turn|Burst|Switch|
|---|---:|---:|---:|---:|
|Poor connection / paged / cold|+748.2|+0.5|-11.6|-2188.3|
|Poor connection / paged / warm|-1646.5|-4.3|-16.5|+1750.5|
|Poor connection / scroll / cold|-1350.6|+2.3|-9.2|-2626.7|
|Poor connection / scroll / warm|-1612.1|+1.3|-3.8|-1052.3|
