# Ohara reader benchmark

Commit `60724cae9450207ed754c6f1af3c63754aaf38dd` · 2026-12-15T00:40:33.947086+00:00 · 60 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 250 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Mobile / paged / cold|3|2233.2 ± 576.6|18|32|1026.7|1026.7|102.0 ± 238.5|162.1 ± 8.0|887.6 ± 207.4|
|Mobile / paged / warm|3|1964.8 ± 108.5|18|33.3|114.7|114.7|41.7 ± 21.2|155.1 ± 7.1|893.8 ± 67.2|
|Mobile / scroll / cold|3|2046.6 ± 19.0|18|32.5|716.1|716.1|70.1 ± 161.2|153.0 ± 7.0|849.9 ± 69.7|
|Mobile / scroll / warm|3|1909.8 ± 114.5|18|31.3|564.6|564.6|86.8 ± 163.7|153.9 ± 6.1|867.8 ± 172.5|
|Poor connection / paged / cold|3|6399.4 ± 432.9|18|42.8|4902.3|4902.3|860.7 ± 1601.7|1404.8 ± 1159.2|4470.7 ± 1534.8|
|Poor connection / paged / warm|3|9376.5 ± 460.8|18|49.5|1510|1510|266.6 ± 419.1|2023.9 ± 883.4|3747.9 ± 919.0|
|Poor connection / scroll / cold|3|6599.3 ± 1600.5|18|34.8|5198.3|5198.3|912.3 ± 1377.1|1538.4 ± 1413.9|4307.3 ± 1304.7|
|Poor connection / scroll / warm|3|7418.0 ± 1253.5|18|38.3|3414.9|3414.9|862.7 ± 1072.2|1181.1 ± 1761.7|5531.2 ± 1599.3|
|Localhost / paged / cold|3|159.4 ± 12.0|18|27.2|51.7|51.7|31.9 ± 10.5|153.8 ± 13.1|58.8 ± 3.9|
|Localhost / paged / warm|3|147.5 ± 10.5|18|28.2|53.8|53.8|31.5 ± 10.4|159.9 ± 14.8|54.8 ± 7.6|
|Localhost / scroll / cold|3|138.5 ± 8.9|18|30.6|35.9|35.9|29.7 ± 4.2|154.1 ± 4.9|57.1 ± 9.1|
|Localhost / scroll / warm|3|141.4 ± 1.3|18|28.6|38.2|38.2|29.7 ± 5.6|151.9 ± 7.7|54.0 ± 7.2|
|LAN / paged / cold|3|265.7 ± 9.4|18|27.4|56.1|56.1|31.8 ± 12.4|156.9 ± 8.5|99.0 ± 2.6|
|LAN / paged / warm|3|200.0 ± 9.4|18|28.4|53.9|53.9|33.9 ± 12.1|156.8 ± 11.1|102.4 ± 12.0|
|LAN / scroll / cold|3|262.3 ± 9.3|18|31.6|38.6|38.6|31.1 ± 5.5|156.2 ± 7.7|94.8 ± 16.3|
|LAN / scroll / warm|3|212.5 ± 11.0|18|29.9|36.5|36.5|29.5 ± 4.8|149.1 ± 6.3|101.8 ± 17.9|
|Remote broadband / paged / cold|3|970.2 ± 12.3|18|26.5|46.5|46.5|28.9 ± 8.4|164.8 ± 3.8|268.9 ± 5.6|
|Remote broadband / paged / warm|3|919.9 ± 10.4|18|25.1|51.8|51.8|29.5 ± 10.1|150.1 ± 6.2|267.6 ± 6.3|
|Remote broadband / scroll / cold|3|969.5 ± 2.8|18|32.1|38.5|38.5|32.3 ± 4.8|159.8 ± 0.4|273.6 ± 1.7|
|Remote broadband / scroll / warm|3|933.2 ± 2.7|18|28.1|37.4|37.4|28.9 ± 4.8|151.8 ± 6.8|337.6 ± 17.6|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Mobile / paged / cold|1979.1|1188.9|4217.5|0.0|0.0|0|0|36.7 ± 5.8|18.4 ± 1.8|
|Mobile / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|30.0 ± 0.0|19.0 ± 1.2|
|Mobile / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 10.0|19.4 ± 1.1|
|Mobile / scroll / warm|1979.1|1188.9|4217.5|0.0|0.0|0|0|33.3 ± 5.8|19.4 ± 0.4|
|Poor connection / paged / cold|1846.0|1188.9|4084.4|0.0|0.0|0|2|36.7 ± 11.5|18.2 ± 1.8|
|Poor connection / paged / warm|1905.1|1188.9|4143.6|0.0|0.0|0|1|43.3 ± 5.8|18.8 ± 1.0|
|Poor connection / scroll / cold|1979.1|1188.9|4217.6|0.0|0.0|0|0|46.7 ± 5.8|19.0 ± 0.9|
|Poor connection / scroll / warm|1979.1|1188.9|4217.6|0.0|0.0|0|0|36.7 ± 5.8|19.3 ± 0.5|
|Localhost / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|60.0 ± 10.0|18.1 ± 1.8|
|Localhost / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|53.3 ± 5.8|18.7 ± 1.1|
|Localhost / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|60.0 ± 0.0|18.8 ± 0.9|
|Localhost / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|56.7 ± 5.8|19.5 ± 0.2|
|LAN / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|53.3 ± 5.8|18.8 ± 1.1|
|LAN / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|33.3 ± 5.8|19.0 ± 0.9|
|LAN / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|50.0 ± 10.0|19.6 ± 0.2|
|LAN / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|36.7 ± 5.8|19.5 ± 0.4|
|Remote broadband / paged / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|33.3 ± 5.8|18.5 ± 1.8|
|Remote broadband / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 10.0|19.1 ± 1.0|
|Remote broadband / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|40.0 ± 10.0|19.4 ± 0.5|
|Remote broadband / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|36.7 ± 5.8|19.5 ± 0.4|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Mobile / paged / cold|3|2246.7 ± 566.7|26.3 ± 6.6|
|Mobile / paged / warm|3|1978.7 ± 98.7|29.0 ± 5.8|
|Mobile / scroll / cold|3|2048.0 ± 18.3|31.9 ± 3.3|
|Mobile / scroll / warm|3|1913.3 ± 116.0|30.7 ± 2.7|
|Poor connection / paged / cold|3|6406.7 ± 423.2|29.5 ± 4.9|
|Poor connection / paged / warm|3|9384.0 ± 463.5|31.8 ± 2.9|
|Poor connection / scroll / cold|3|6600.0 ± 1600.4|31.5 ± 2.9|
|Poor connection / scroll / warm|3|7420.0 ± 1253.5|32.1 ± 2.9|
|Localhost / paged / cold|3|133.3 ± 6.1|25.5 ± 6.0|
|Localhost / paged / warm|3|133.3 ± 10.1|25.3 ± 6.2|
|Localhost / scroll / cold|3|122.7 ± 8.3|29.4 ± 4.2|
|Localhost / scroll / warm|3|120.0 ± 6.9|29.4 ± 5.6|
|LAN / paged / cold|3|222.7 ± 14.0|24.8 ± 6.7|
|LAN / paged / warm|3|208.0 ± 18.3|26.7 ± 7.6|
|LAN / scroll / cold|3|213.3 ± 8.3|30.8 ± 5.5|
|LAN / scroll / warm|3|214.7 ± 11.5|29.3 ± 4.9|
|Remote broadband / paged / cold|3|838.7 ± 6.1|24.3 ± 6.4|
|Remote broadband / paged / warm|3|696.0 ± 24.3|24.6 ± 7.3|
|Remote broadband / scroll / cold|3|856.0 ± 24.3|32.0 ± 4.8|
|Remote broadband / scroll / warm|3|666.7 ± 14.0|28.6 ± 4.7|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Mobile / paged / cold|0.0|2184.5|48.7|0.0|759.0|0.0|0.0|
|Mobile / paged / warm|0.0|1917.6|47.2|0.0|759.0|0.0|0.0|
|Mobile / scroll / cold|0.0|2004.9|41.7|0.0|759.0|0.0|0.0|
|Mobile / scroll / warm|0.0|1863.4|46.4|0.0|759.0|0.0|0.0|
|Poor connection / paged / cold|0.0|6353.1|46.3|0.0|759.0|0.0|0.0|
|Poor connection / paged / warm|0.0|9333.5|43.0|0.0|759.0|0.0|0.0|
|Poor connection / scroll / cold|0.0|6563.0|36.3|0.0|759.0|0.0|0.0|
|Poor connection / scroll / warm|0.0|7374.8|43.3|0.0|759.0|0.0|0.0|
|Localhost / paged / cold|0.0|87.4|72.0|0.0|759.0|0.0|0.0|
|Localhost / paged / warm|0.0|82.8|64.6|0.0|759.0|0.0|0.0|
|Localhost / scroll / cold|0.0|87.3|51.2|0.0|759.0|0.0|0.0|
|Localhost / scroll / warm|0.0|88.1|53.3|0.0|759.0|0.0|0.0|
|LAN / paged / cold|0.0|181.0|84.7|0.0|759.0|0.0|0.0|
|LAN / paged / warm|0.0|151.9|48.1|0.0|759.0|0.0|0.0|
|LAN / scroll / cold|0.0|178.3|84.0|0.0|759.0|0.0|0.0|
|LAN / scroll / warm|0.0|170.3|42.2|0.0|759.0|0.0|0.0|
|Remote broadband / paged / cold|0.0|798.4|171.9|0.0|759.0|0.0|0.0|
|Remote broadband / paged / warm|0.0|659.0|261.0|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / cold|0.0|840.1|129.4|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / warm|0.0|648.8|284.4|0.0|759.0|0.0|0.0|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Mobile / paged / cold|0.0|2 / 18|2|
|Mobile / paged / warm|1.3|0 / 18|0|
|Mobile / scroll / cold|1.0|1 / 18|1|
|Mobile / scroll / warm|0.7|2 / 18|2|
|Poor connection / paged / cold|0.0|5 / 18|5|
|Poor connection / paged / warm|3.0|6 / 18|6|
|Poor connection / scroll / cold|0.7|9 / 18|9|
|Poor connection / scroll / warm|0.7|8 / 18|8|
|Localhost / paged / cold|0.7|0 / 18|0|
|Localhost / paged / warm|0.3|0 / 18|0|
|Localhost / scroll / cold|0.3|0 / 18|0|
|Localhost / scroll / warm|0.0|0 / 18|0|
|LAN / paged / cold|0.7|0 / 18|0|
|LAN / paged / warm|0.3|0 / 18|0|
|LAN / scroll / cold|0.3|0 / 18|0|
|LAN / scroll / warm|1.0|0 / 18|0|
|Remote broadband / paged / cold|0.0|0 / 18|0|
|Remote broadband / paged / warm|0.3|0 / 18|0|
|Remote broadband / scroll / cold|1.7|0 / 18|0|
|Remote broadband / scroll / warm|1.0|0 / 18|0|

## Network verification

Configured RTT, shared rate and packet loss with final kernel counters. The unshaped loopback has no queue counters.

**Mobile** · 100 ms added · 10 Mbps · 0.5% loss

```
qdisc netem 8008: root refcnt 2 limit 1000 delay 50ms loss 0.5% rate 10Mbit seed 827
 Sent 55942814 bytes 57856 pkt (dropped 215, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 8009: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 56063006 bytes 59381 pkt (dropped 932, overlimits 0 requeues 0)
 backlog 330b 5p requeues 0
```

**Localhost** · 0 ms added · unlimited · 0% loss

```
qdisc noqueue 0: root refcnt 2
 Sent 0 bytes 0 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 0b 0p requeues 0
```

**LAN** · 5 ms added · 100 Mbps · 0% loss

```
qdisc netem 800a: root refcnt 2 limit 1000 delay 2.5ms rate 100Mbit seed 827
 Sent 55412782 bytes 50208 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Remote broadband** · 50 ms added · 50 Mbps · 0% loss

```
qdisc netem 800b: root refcnt 2 limit 1000 delay 25ms rate 50Mbit seed 827
 Sent 55949272 bytes 58355 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```


## CBZ extraction

Open, sort, inflate one rotating page and close took 920.7 ± 25.7 µs/op.

```
goos: linux
goarch: amd64
pkg: ohara/src
cpu: 12th Gen Intel(R) Core(TM) i5-12400F
BenchmarkExtract-12    	     631	    885196 ns/op	   15693 B/op	     132 allocs/op
BenchmarkExtract-12    	     657	    902712 ns/op	   15526 B/op	     132 allocs/op
BenchmarkExtract-12    	     586	    941719 ns/op	   15532 B/op	     132 allocs/op
BenchmarkExtract-12    	     613	    929828 ns/op	   15528 B/op	     132 allocs/op
BenchmarkExtract-12    	     660	    943877 ns/op	   15446 B/op	     132 allocs/op
PASS
```

## Journey comparison

Previous Chrome 159.0.8154.59 at `39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b`. Current Chrome 159.0.8154.59.
Means across matched modes and visits. Journey includes scripted pauses through the first visible page of the next chapter. Traffic includes the settling period. Stalls are sequential turns of at least 250 ms.

|Profile|Run|Journeys|Journey s|First ms|Turn ms|Burst ms|Switch ms|Stalls|KiB|
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost|Previous|12|2.77|260|36|163|69|0/72|4217|
|Localhost|Current|12|2.60|147|31|155|56|0/72|4217|
|LAN|Previous|12|2.85|290|36|162|109|0/72|4217|
|LAN|Current|12|2.74|235|32|155|100|0/72|4217|
|Remote broadband|Previous|12|3.64|894|37|160|300|0/72|4217|
|Remote broadband|Current|12|3.64|948|30|157|287|0/72|4217|
|Mobile|Previous|12|5.59|2089|67|231|839|5/72|4203|
|Mobile|Current|12|5.56|2039|75|156|875|5/72|4217|
|Poor connection|Previous|12|22.39|7220|934|3182|4340|34/72|4173|
|Poor connection|Current|12|19.90|7448|726|1537|4514|28/72|4166|

## Rapid navigation

Burst includes input spacing. Final wait starts after the last advance. Times are in ms with sample SD. Ready counts journeys where the destination response finished before the burst. Avatar active counts transfers in progress when the burst began. Neither count measures image presentation.

|Profile|Run|Bursts|Mean ± SD|Median|Worst|Final wait ± SD|Ready|Avatar active|
|---|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost|Previous|12|162.6 ± 9.0|159.7|178.7|38.5 ± 9.0|12|0|
|Localhost|Current|12|154.9 ± 9.8|151.3|168.9|29.9 ± 9.3|12|0|
|LAN|Previous|12|161.6 ± 9.1|161.3|181.7|36.4 ± 7.7|12|0|
|LAN|Current|12|154.8 ± 8.1|155.9|166.0|30.8 ± 8.2|12|0|
|Remote broadband|Previous|12|160.1 ± 10.6|158.9|175.8|34.2 ± 9.4|12|0|
|Remote broadband|Current|12|156.7 ± 7.5|159.5|168.1|32.2 ± 7.8|12|0|
|Mobile|Previous|12|231.4 ± 110.7|177.4|532.6|103.5 ± 111.7|5|10|
|Mobile|Current|12|156.0 ± 7.1|156.3|171.2|31.5 ± 7.8|11|0|
|Poor connection|Previous|12|3182.4 ± 1185.1|3036.9|5349.7|3057.0 ± 1185.2|0|12|
|Poor connection|Current|12|1537.1 ± 1190.8|1253.3|3215.3|1410.4 ± 1190.8|2|0|

## Median change in ms versus 39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b

Positive means slower. Check browser, machine and sample counts before attribution.

|Group|First|Turn|Burst|Switch|
|---|---:|---:|---:|---:|
|Mobile / paged / cold|-164.2|-15.2|-73.5|+178.7|
|Mobile / paged / warm|+77.1|-9.1|-8.4|-29.1|
|Mobile / scroll / cold|-69.7|-1.7|-8.7|+139.8|
|Mobile / scroll / warm|+22.7|-1.6|-96.4|-61.6|
|Poor connection / paged / cold|+434.0|-311.9|-2086.5|+752.7|
|Poor connection / paged / warm|+2955.2|+4.1|-480.4|-175.7|
|Poor connection / scroll / cold|-417.6|-411.8|-1684.9|+1021.0|
|Poor connection / scroll / warm|-1377.7|+38.5|-3314.0|+269.3|
|Localhost / paged / cold|-106.6|-2.5|-21.8|-4.4|
|Localhost / paged / warm|-108.5|-12.8|+0.3|-10.2|
|Localhost / scroll / cold|-112.7|-2.4|-7.4|-10.2|
|Localhost / scroll / warm|-102.0|-5.9|-7.8|-20.0|
|LAN / paged / cold|-35.5|-11.0|-4.9|-5.7|
|LAN / paged / warm|-66.7|-12.8|-10.1|-12.1|
|LAN / scroll / cold|-46.5|-1.6|-0.2|-15.0|
|LAN / scroll / warm|-78.4|-3.0|-15.7|-14.4|
|Remote broadband / paged / cold|-49.7|-18.4|-7.6|-13.1|
|Remote broadband / paged / warm|+242.6|-17.6|-9.0|-19.1|
|Remote broadband / scroll / cold|-68.0|+1.0|+6.9|-52.1|
|Remote broadband / scroll / warm|+236.2|-3.7|-10.1|+39.9|
