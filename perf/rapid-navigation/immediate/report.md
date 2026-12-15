# Ohara reader benchmark

Commit `a4de749589cce6e6744ffca00cd6e1b7854a5da3` · 2026-12-15T00:30:38.710015+00:00 · 60 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 250 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|3|162.7 ± 9.4|18|30.3|50.9|50.9|32.4 ± 7.8|161.5 ± 17.0|53.2 ± 6.5|
|Localhost / paged / warm|3|151.2 ± 4.4|18|28.9|49.2|49.2|29.5 ± 8.3|169.5 ± 1.8|57.4 ± 8.5|
|Localhost / scroll / cold|3|156.6 ± 15.3|18|31.4|39.1|39.1|31.0 ± 4.9|153.6 ± 8.0|56.7 ± 3.4|
|Localhost / scroll / warm|3|144.7 ± 5.6|18|30.4|48.8|48.8|32.0 ± 6.6|152.9 ± 6.6|55.2 ± 4.3|
|LAN / paged / cold|3|268.1 ± 4.2|18|27.6|51.4|51.4|31.5 ± 9.4|152.9 ± 5.6|92.8 ± 5.9|
|LAN / paged / warm|3|190.7 ± 23.0|18|28.7|52.7|52.7|30.4 ± 9.2|154.0 ± 5.8|99.4 ± 10.4|
|LAN / scroll / cold|3|253.9 ± 2.5|18|30.7|38.8|38.8|30.9 ± 4.9|152.4 ± 4.9|99.2 ± 16.4|
|LAN / scroll / warm|3|220.3 ± 8.4|18|30.1|39.3|39.3|31.1 ± 4.6|153.6 ± 1.4|109.9 ± 10.3|
|Remote broadband / paged / cold|3|975.9 ± 24.8|18|30.7|55.6|55.6|32.0 ± 10.3|167.9 ± 6.2|327.3 ± 4.0|
|Remote broadband / paged / warm|3|613.9 ± 28.7|18|32.9|49.8|49.8|34.0 ± 9.2|159.9 ± 4.8|266.7 ± 6.6|
|Remote broadband / scroll / cold|3|974.9 ± 9.0|18|30.5|48.1|48.1|31.1 ± 6.9|152.6 ± 4.7|271.2 ± 4.8|
|Remote broadband / scroll / warm|3|836.3 ± 165.6|18|29.2|37.5|37.5|30.4 ± 4.4|156.7 ± 4.6|326.2 ± 3.3|
|Mobile / paged / cold|3|2428.9 ± 797.2|18|47.8|664.9|664.9|80.6 ± 147.6|162.2 ± 1.5|1289.4 ± 675.2|
|Mobile / paged / warm|3|1900.1 ± 241.6|18|46.8|148.7|148.7|50.9 ± 34.4|154.8 ± 11.8|924.3 ± 57.7|
|Mobile / scroll / cold|3|2188.2 ± 247.6|18|32.2|99.6|99.6|36.4 ± 15.9|159.9 ± 8.9|847.3 ± 168.3|
|Mobile / scroll / warm|3|2011.8 ± 92.1|18|32.3|297.7|297.7|46.6 ± 62.7|162.5 ± 3.8|903.3 ± 143.6|
|Poor connection / paged / cold|3|6745.5 ± 1444.7|18|41.7|3758|3758|867.1 ± 1292.1|854.4 ± 1200.9|2675.3 ± 615.2|
|Poor connection / paged / warm|3|7178.2 ± 682.5|18|36.5|3378.8|3378.8|758.2 ± 1099.4|1455.9 ± 1293.2|5729.6 ± 3030.4|
|Poor connection / scroll / cold|3|8225.4 ± 255.9|18|32.5|3959|3959|699.7 ± 1231.1|491.8 ± 594.2|5001.6 ± 2644.1|
|Poor connection / scroll / warm|3|7104.3 ± 422.2|18|714.6|4521.1|4521.1|1065.9 ± 1224.8|447.2 ± 285.2|3411.7 ± 936.6|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|63.3 ± 5.8|18.6 ± 1.0|
|Localhost / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|56.7 ± 5.8|19.0 ± 0.9|
|Localhost / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|53.3 ± 5.8|19.3 ± 0.4|
|Localhost / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|50.0 ± 0.0|19.4 ± 0.3|
|LAN / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 0.0|18.4 ± 1.8|
|LAN / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|46.7 ± 5.8|19.0 ± 1.3|
|LAN / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 0.0|19.6 ± 0.7|
|LAN / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 0.0|19.5 ± 0.4|
|Remote broadband / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 0.0|18.7 ± 1.1|
|Remote broadband / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|26.7 ± 5.8|19.1 ± 0.8|
|Remote broadband / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|36.7 ± 5.8|19.4 ± 0.5|
|Remote broadband / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|33.3 ± 5.8|19.4 ± 0.4|
|Mobile / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|36.7 ± 5.8|18.7 ± 1.1|
|Mobile / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|33.3 ± 5.8|19.0 ± 0.9|
|Mobile / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|36.7 ± 5.8|19.4 ± 0.6|
|Mobile / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 0.0|19.4 ± 0.4|
|Poor connection / paged / cold|1979.1|1188.9|4217.5|0.0|0.0|0|0|40.0 ± 0.0|18.2 ± 2.0|
|Poor connection / paged / warm|1979.1|1188.9|4217.5|0.0|0.0|0|0|43.3 ± 5.8|18.9 ± 1.1|
|Poor connection / scroll / cold|1979.1|1188.9|4217.5|0.0|0.0|0|0|40.0 ± 10.0|19.0 ± 0.7|
|Poor connection / scroll / warm|1979.1|1188.9|4217.6|0.0|0.0|0|0|40.0 ± 10.0|19.3 ± 0.3|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Localhost / paged / cold|3|169.3 ± 62.8|26.0 ± 4.4|
|Localhost / paged / warm|3|130.7 ± 10.1|24.1 ± 5.9|
|Localhost / scroll / cold|3|125.3 ± 18.0|30.7 ± 4.9|
|Localhost / scroll / warm|3|124.0 ± 12.0|31.7 ± 6.6|
|LAN / paged / cold|3|214.7 ± 12.9|25.5 ± 5.8|
|LAN / paged / warm|3|198.7 ± 30.6|25.0 ± 5.8|
|LAN / scroll / cold|3|228.0 ± 20.8|30.7 ± 4.9|
|LAN / scroll / warm|3|221.3 ± 8.3|30.8 ± 4.7|
|Remote broadband / paged / cold|3|828.0 ± 8.0|26.1 ± 5.7|
|Remote broadband / paged / warm|3|625.3 ± 37.2|27.5 ± 5.5|
|Remote broadband / scroll / cold|3|882.7 ± 34.0|30.7 ± 6.8|
|Remote broadband / scroll / warm|3|665.3 ± 23.4|30.1 ± 4.5|
|Mobile / paged / cold|3|2430.7 ± 797.3|30.2 ± 4.7|
|Mobile / paged / warm|3|1913.3 ± 231.4|29.9 ± 5.4|
|Mobile / scroll / cold|3|2192.0 ± 245.8|32.3 ± 1.8|
|Mobile / scroll / warm|3|2014.7 ± 92.0|31.6 ± 2.3|
|Poor connection / paged / cold|3|6746.7 ± 1445.1|30.0 ± 4.6|
|Poor connection / paged / warm|3|7181.3 ± 682.5|28.8 ± 5.6|
|Poor connection / scroll / cold|3|8228.0 ± 256.6|31.8 ± 3.3|
|Poor connection / scroll / warm|3|7101.3 ± 429.3|31.8 ± 3.3|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|0.0|87.8|74.9|0.0|759.0|0.0|0.0|
|Localhost / paged / warm|0.0|82.0|69.2|0.0|759.0|0.0|0.0|
|Localhost / scroll / cold|0.0|90.2|66.4|0.0|759.0|0.0|0.0|
|Localhost / scroll / warm|0.0|87.1|57.6|0.0|759.0|0.0|0.0|
|LAN / paged / cold|0.0|174.3|93.8|0.0|759.0|0.0|0.0|
|LAN / paged / warm|0.0|150.1|40.6|0.0|759.0|0.0|0.0|
|LAN / scroll / cold|0.0|191.1|62.8|0.0|759.0|0.0|0.0|
|LAN / scroll / warm|0.0|179.4|40.9|0.0|759.0|0.0|0.0|
|Remote broadband / paged / cold|0.0|795.0|180.9|0.0|759.0|0.0|0.0|
|Remote broadband / paged / warm|0.0|572.8|41.1|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / cold|0.0|860.5|114.4|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / warm|0.0|641.8|194.6|0.0|759.0|0.0|0.0|
|Mobile / paged / cold|0.0|2387.5|41.4|0.0|759.0|0.0|0.0|
|Mobile / paged / warm|0.0|1855.9|44.2|0.0|759.0|0.0|0.0|
|Mobile / scroll / cold|0.0|2145.0|43.2|0.0|759.0|0.0|0.0|
|Mobile / scroll / warm|0.0|1966.5|45.4|0.0|759.0|0.0|0.0|
|Poor connection / paged / cold|0.0|6698.7|46.8|0.0|759.0|0.0|0.0|
|Poor connection / paged / warm|0.0|7131.3|46.9|0.0|759.0|0.0|0.0|
|Poor connection / scroll / cold|0.0|8187.9|37.5|0.0|759.0|0.0|0.0|
|Poor connection / scroll / warm|0.0|7060.2|44.1|0.0|759.0|0.0|0.0|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Localhost / paged / cold|0.7|0 / 18|0|
|Localhost / paged / warm|0.0|0 / 18|0|
|Localhost / scroll / cold|0.3|0 / 18|0|
|Localhost / scroll / warm|0.0|0 / 18|0|
|LAN / paged / cold|0.3|0 / 18|0|
|LAN / paged / warm|0.3|0 / 18|0|
|LAN / scroll / cold|1.0|0 / 18|0|
|LAN / scroll / warm|1.7|0 / 18|0|
|Remote broadband / paged / cold|0.0|0 / 18|0|
|Remote broadband / paged / warm|0.3|0 / 18|0|
|Remote broadband / scroll / cold|1.7|0 / 18|0|
|Remote broadband / scroll / warm|1.0|0 / 18|0|
|Mobile / paged / cold|0.7|1 / 18|1|
|Mobile / paged / warm|0.7|0 / 18|0|
|Mobile / scroll / cold|1.0|0 / 18|0|
|Mobile / scroll / warm|1.3|1 / 18|1|
|Poor connection / paged / cold|0.3|6 / 18|6|
|Poor connection / paged / warm|2.0|7 / 18|7|
|Poor connection / scroll / cold|1.7|6 / 18|6|
|Poor connection / scroll / warm|0.3|10 / 18|10|

## Network verification

Configured RTT, shared rate and packet loss with final kernel counters. The unshaped loopback has no queue counters.

**Localhost** · 0 ms added · unlimited · 0% loss

```
qdisc noqueue 0: root refcnt 2
 Sent 0 bytes 0 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 0b 0p requeues 0
```

**LAN** · 5 ms added · 100 Mbps · 0% loss

```
qdisc netem 8003: root refcnt 2 limit 1000 delay 2.5ms rate 100Mbit seed 827
 Sent 55422448 bytes 50365 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Remote broadband** · 50 ms added · 50 Mbps · 0% loss

```
qdisc netem 8004: root refcnt 2 limit 1000 delay 25ms rate 50Mbit seed 827
 Sent 55899934 bytes 57618 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Mobile** · 100 ms added · 10 Mbps · 0.5% loss

```
qdisc netem 8005: root refcnt 2 limit 1000 delay 50ms loss 0.5% rate 10Mbit seed 827
 Sent 55952918 bytes 58060 pkt (dropped 216, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 8006: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 56144527 bytes 59686 pkt (dropped 938, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```


## CBZ extraction

Open, sort, inflate one rotating page and close took 913.1 ± 55.6 µs/op.

```
goos: linux
goarch: amd64
pkg: ohara/src
cpu: 12th Gen Intel(R) Core(TM) i5-12400F
BenchmarkExtract-12    	     692	    896109 ns/op	   15605 B/op	     132 allocs/op
BenchmarkExtract-12    	     670	    872686 ns/op	   15446 B/op	     132 allocs/op
BenchmarkExtract-12    	     672	   1011088 ns/op	   15603 B/op	     132 allocs/op
BenchmarkExtract-12    	     721	    892506 ns/op	   15591 B/op	     132 allocs/op
BenchmarkExtract-12    	     693	    893152 ns/op	   15533 B/op	     132 allocs/op
PASS
```

## Journey comparison

Previous Chrome 159.0.8154.59 at `39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b`. Current Chrome 159.0.8154.59.
Means across matched modes and visits. Journey includes scripted pauses through the first visible page of the next chapter. Traffic includes the settling period. Stalls are sequential turns of at least 250 ms.

|Profile|Run|Journeys|Journey s|First ms|Turn ms|Burst ms|Switch ms|Stalls|KiB|
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost|Previous|12|2.77|260|36|163|69|0/72|4217|
|Localhost|Current|12|2.62|154|31|159|56|0/72|4217|
|LAN|Previous|12|2.85|290|36|162|109|0/72|4217|
|LAN|Current|12|2.74|233|31|153|100|0/72|4217|
|Remote broadband|Previous|12|3.64|894|37|160|300|0/72|4217|
|Remote broadband|Current|12|3.55|850|32|159|298|0/72|4217|
|Mobile|Previous|12|5.59|2089|67|231|839|5/72|4203|
|Mobile|Current|12|5.63|2132|54|160|991|2/72|4217|
|Poor connection|Previous|12|22.39|7220|934|3182|4340|34/72|4173|
|Poor connection|Current|12|19.47|7313|848|812|4205|29/72|4218|

## Rapid navigation

Burst includes input spacing. Final wait starts after the last advance. Times are in ms with sample SD. Ready counts journeys where the destination response finished before the burst. Avatar active counts transfers in progress when the burst began. Neither count measures image presentation.

|Profile|Run|Bursts|Mean ± SD|Median|Worst|Final wait ± SD|Ready|Avatar active|
|---|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost|Previous|12|162.6 ± 9.0|159.7|178.7|38.5 ± 9.0|12|0|
|Localhost|Current|12|159.4 ± 11.1|157.8|180.7|34.5 ± 9.4|12|0|
|LAN|Previous|12|161.6 ± 9.1|161.3|181.7|36.4 ± 7.7|12|0|
|LAN|Current|12|153.2 ± 4.1|153.8|159.2|28.7 ± 4.5|12|0|
|Remote broadband|Previous|12|160.1 ± 10.6|158.9|175.8|34.2 ± 9.4|12|0|
|Remote broadband|Current|12|159.3 ± 7.3|159.3|173.8|34.4 ± 7.5|12|0|
|Mobile|Previous|12|231.4 ± 110.7|177.4|532.6|103.5 ± 111.7|5|10|
|Mobile|Current|12|159.8 ± 7.3|161.9|168.4|34.0 ± 6.4|12|12|
|Poor connection|Previous|12|3182.4 ± 1185.1|3036.9|5349.7|3057.0 ± 1185.2|0|12|
|Poor connection|Current|12|812.3 ± 907.3|339.9|2780.1|687.9 ± 907.5|5|4|

## Median change in ms versus 39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b

Positive means slower. Check browser, machine and sample counts before attribution.

|Group|First|Turn|Burst|Switch|
|---|---:|---:|---:|---:|
|Localhost / paged / cold|-100.8|-1.0|-12.9|-9.6|
|Localhost / paged / warm|-101.6|-12.0|+1.6|-5.5|
|Localhost / scroll / cold|-92.4|-1.4|-1.5|-10.5|
|Localhost / scroll / warm|-99.3|-4.4|-1.0|-23.9|
|LAN / paged / cold|-38.0|-10.6|-6.2|-13.9|
|LAN / paged / warm|-79.3|-13.8|-17.6|-17.5|
|LAN / scroll / cold|-59.2|-2.5|-8.3|-3.0|
|LAN / scroll / warm|-63.0|-3.2|-8.3|+4.6|
|Remote broadband / paged / cold|-46.7|-15.0|-4.9|+45.8|
|Remote broadband / paged / warm|-54.7|-10.4|+6.0|-22.0|
|Remote broadband / scroll / cold|-61.2|-0.6|+0.8|-56.9|
|Remote broadband / scroll / warm|+225.2|-2.4|+0.1|+37.3|
|Mobile / paged / cold|-101.1|+0.4|-70.0|+271.9|
|Mobile / paged / warm|-5.6|-1.1|-14.5|-5.1|
|Mobile / scroll / cold|-31.7|-2.1|-0.4|+115.7|
|Mobile / scroll / warm|+117.7|-0.7|-87.6|+75.1|
|Poor connection / paged / cold|+298.0|-312.1|-2663.9|-563.6|
|Poor connection / paged / warm|+612.0|-2.6|-1503.2|+685.8|
|Poor connection / scroll / cold|+1887.2|-603.4|-3029.7|+2845.3|
|Poor connection / scroll / warm|-1911.8|+687.5|-2996.6|-3248.5|
