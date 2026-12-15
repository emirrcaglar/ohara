# Ohara reader benchmark

Commit `39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b` · 2026-12-15T00:18:28.858027+00:00 · 4 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 3000 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|1|6432.3|6|41.1|56.6|56.6|43.5 ± 6.9|160.3|5004.2|
|Poor connection / paged / warm|1|7332.4|6|49.3|53.5|53.5|44.3 ± 10.7|171.0|3264.5|
|Poor connection / scroll / cold|1|7815.2|6|29.6|31.4|31.4|29.9 ± 0.8|164.5|5472.0|
|Poor connection / scroll / warm|1|7002.7|6|27|34|34|28.8 ± 3.2|160.8|3253.6|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|1979.1|1188.9|4217.7|0.0|0.0|0|0|100.0|16.3|
|Poor connection / paged / warm|1979.1|1188.9|4217.7|0.0|0.0|0|0|100.0|18.0|
|Poor connection / scroll / cold|1979.1|1188.9|4217.7|0.0|0.0|0|0|80.0|18.9|
|Poor connection / scroll / warm|1979.1|1188.9|4217.7|0.0|0.0|0|0|70.0|19.1|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Poor connection / paged / cold|1|6468.0|33.5 ± 3.5|
|Poor connection / paged / warm|1|7352.0|30.1 ± 4.3|
|Poor connection / scroll / cold|1|7832.0|29.5 ± 0.8|
|Poor connection / scroll / warm|1|7004.0|28.5 ± 3.2|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Poor connection / paged / cold|0.0|6378.8|53.5|0.0|759.0|0.0|0.0|
|Poor connection / paged / warm|0.0|7288.9|43.5|0.0|759.0|0.0|0.0|
|Poor connection / scroll / cold|0.0|7769.6|45.6|0.0|759.0|0.0|0.0|
|Poor connection / scroll / warm|0.0|6953.1|49.6|0.0|759.0|0.0|0.0|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Poor connection / paged / cold|0.0|0 / 6|0|
|Poor connection / paged / warm|2.0|0 / 6|0|
|Poor connection / scroll / cold|1.0|0 / 6|0|
|Poor connection / scroll / warm|0.0|0 / 6|0|

## Network verification

Configured RTT, shared rate and packet loss with final kernel counters. The unshaped loopback has no queue counters.

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 800d: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 18718904 bytes 19838 pkt (dropped 311, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```
