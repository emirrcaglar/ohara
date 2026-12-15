# Ohara reader benchmark

Commit `470c85856f161cceaa6c7bc82ee4de950112cd19` · 2026-12-15T00:16:21.404961+00:00 · 12 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 250 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|3|428.9 ± 138.9|18|32.7|51|51|36.2 ± 9.9|172.7 ± 2.9|64.5 ± 6.9|
|Localhost / paged / warm|3|299.0 ± 7.9|18|39.3|59.7|59.7|39.9 ± 11.9|165.1 ± 16.2|72.7 ± 9.6|
|Localhost / scroll / cold|3|352.8 ± 24.7|18|34.2|49.8|49.8|34.9 ± 6.9|159.2 ± 8.5|76.6 ± 1.6|
|Localhost / scroll / warm|3|324.6 ± 36.0|18|33.4|47.7|47.7|35.4 ± 6.0|154.1 ± 1.9|72.6 ± 7.3|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|1979.1|1188.9|4372.9|11.3|167.1|0|0|106.7 ± 40.4|19.1 ± 1.3|
|Localhost / paged / warm|1979.1|1188.9|4382.6|11.0|167.0|0|0|156.7 ± 45.1|19.5 ± 0.8|
|Localhost / scroll / cold|3101.8|1188.9|5496.8|17.0|1289.8|0|1|263.3 ± 102.1|19.9 ± 0.6|
|Localhost / scroll / warm|3166.9|1188.9|5570.4|17.0|1354.8|0|0|173.3 ± 80.8|19.8 ± 0.1|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Localhost / paged / cold|3|374.0 ± 183.3|27.5 ± 6.5|
|Localhost / paged / warm|3|251.5 ± 8.4|28.5 ± 6.9|
|Localhost / scroll / cold|3|321.6 ± 9.6|34.5 ± 6.9|
|Localhost / scroll / warm|3|270.0 ± 21.2|35.0 ± 5.9|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|115.3|276.4|152.5|0.0|759.0|182.2|0.0|
|Localhost / paged / warm|40.8|192.3|106.6|0.0|759.0|182.2|0.7|
|Localhost / scroll / cold|85.6|269.1|83.7|6.0|759.0|182.2|2.0|
|Localhost / scroll / warm|47.3|232.6|91.9|6.0|759.0|182.2|0.3|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Localhost / paged / cold|0.3|0 / 18|0|
|Localhost / paged / warm|0.0|0 / 18|0|
|Localhost / scroll / cold|1.7|0 / 18|0|
|Localhost / scroll / warm|0.3|0 / 18|0|

## Network verification

Configured RTT, shared rate and packet loss with final kernel counters. The unshaped loopback has no queue counters.

**Localhost** · 0 ms added · unlimited · 0% loss

```
qdisc noqueue 0: root refcnt 2
 Sent 0 bytes 0 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 0b 0p requeues 0
```


## CBZ extraction

Open, sort, inflate one rotating page and close took 1729.6 ± 108.0 µs/op.

```
goos: linux
goarch: amd64
pkg: ohara/src
cpu: 12th Gen Intel(R) Core(TM) i5-12400F
BenchmarkExtract-12    	     354	   1679495 ns/op	   15740 B/op	     132 allocs/op
BenchmarkExtract-12    	     370	   1638820 ns/op	   15587 B/op	     132 allocs/op
BenchmarkExtract-12    	     381	   1639328 ns/op	   15443 B/op	     132 allocs/op
BenchmarkExtract-12    	     340	   1822964 ns/op	   15758 B/op	     132 allocs/op
BenchmarkExtract-12    	     322	   1867581 ns/op	   15610 B/op	     132 allocs/op
PASS
```
