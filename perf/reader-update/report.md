# Ohara reader benchmark

[Interpretation and ranked investigations](findings.md)

Commit `39d93f5dc9fd7fb8aac6c6a2d887299a3a541c7b` · 2026-12-15T00:06:31.804650+00:00 · 60 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.59 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7
Page dwell 250 ms · burst interval 60 ms

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|3|298.2 ± 66.5|18|30.5|54.8|54.8|34.8 ± 10.5|170.1 ± 6.2|61.3 ± 3.8|
|Localhost / paged / warm|3|253.0 ± 6.1|18|40.7|55.9|55.9|39.3 ± 9.8|168.1 ± 10.6|65.2 ± 5.4|
|Localhost / scroll / cold|3|241.4 ± 27.2|18|32.5|41.3|41.3|33.7 ± 4.7|157.2 ± 3.2|72.0 ± 17.0|
|Localhost / scroll / warm|3|248.8 ± 22.1|18|35.3|52.3|52.3|35.3 ± 8.2|155.2 ± 5.5|79.2 ± 5.0|
|LAN / paged / cold|3|299.1 ± 30.2|18|38.2|56.4|56.4|36.1 ± 12.4|155.8 ± 9.0|106.4 ± 16.5|
|LAN / paged / warm|3|262.4 ± 13.1|18|42.4|57|57|41.0 ± 10.5|170.0 ± 13.3|117.5 ± 20.4|
|LAN / scroll / cold|3|312.7 ± 11.2|18|31.7|42.3|42.3|33.4 ± 5.5|160.2 ± 3.3|106.9 ± 2.9|
|LAN / scroll / warm|3|285.1 ± 8.9|18|31.9|46.5|46.5|33.4 ± 6.0|160.4 ± 4.4|107.1 ± 4.3|
|Remote broadband / paged / cold|3|1021.7 ± 5.9|18|45.5|61.9|61.9|42.3 ± 11.6|172.5 ± 3.8|297.5 ± 34.9|
|Remote broadband / paged / warm|3|739.7 ± 167.9|18|42.6|55.3|55.3|41.6 ± 11.3|153.2 ± 7.9|297.8 ± 33.2|
|Remote broadband / scroll / cold|3|1042.0 ± 38.6|18|30.8|40.1|40.1|31.6 ± 4.6|154.0 ± 5.4|310.2 ± 32.3|
|Remote broadband / scroll / warm|3|772.4 ± 148.2|18|31.9|37.8|37.8|31.7 ± 4.5|160.7 ± 12.6|296.3 ± 28.8|
|Mobile / paged / cold|3|2515.4 ± 742.1|18|47.2|96.9|96.9|44.6 ± 15.3|246.9 ± 74.5|729.0 ± 32.9|
|Mobile / paged / warm|3|1830.2 ± 161.2|18|48.1|399.7|399.7|89.6 ± 115.2|162.2 ± 12.6|965.8 ± 52.3|
|Mobile / scroll / cold|3|2116.9 ± 121.1|18|33.3|299.4|299.4|59.2 ± 71.4|284.0 ± 215.4|821.3 ± 216.0|
|Mobile / scroll / warm|3|1891.5 ± 125.3|18|32.9|372.7|372.7|74.6 ± 96.4|232.4 ± 60.0|841.3 ± 15.5|
|Poor connection / paged / cold|3|6215.8 ± 265.1|18|349|4215.7|4215.7|971.0 ± 1278.5|3047.6 ± 1126.0|3388.8 ± 277.7|
|Poor connection / paged / warm|3|7272.7 ± 1488.7|18|44.1|4113|4113|789.0 ± 1287.4|3145.8 ± 982.8|5507.1 ± 2586.4|
|Poor connection / scroll / cold|3|6445.2 ± 860.1|18|613.6|3126.9|3126.9|1183.9 ± 1262.5|2894.2 ± 1533.9|2828.7 ± 571.1|
|Poor connection / scroll / warm|3|8944.5 ± 322.0|18|32.9|3598.7|3598.7|793.9 ± 1170.9|3641.8 ± 1633.1|5634.3 ± 1755.4|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|110.0 ± 43.6|18.3 ± 1.8|
|Localhost / paged / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|70.0 ± 10.0|19.0 ± 0.8|
|Localhost / scroll / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|106.7 ± 35.1|19.2 ± 0.8|
|Localhost / scroll / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|180.0 ± 43.6|19.8 ± 0.3|
|LAN / paged / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|76.7 ± 20.8|19.0 ± 1.3|
|LAN / paged / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|96.7 ± 47.3|19.2 ± 1.1|
|LAN / scroll / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|100.0 ± 36.1|19.6 ± 0.7|
|LAN / scroll / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|103.3 ± 41.6|19.8 ± 0.6|
|Remote broadband / paged / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|70.0 ± 17.3|18.8 ± 1.3|
|Remote broadband / paged / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|70.0 ± 0.0|19.0 ± 1.1|
|Remote broadband / scroll / cold|1979.1|1188.9|4217.3|0.0|0.0|0|0|70.0 ± 17.3|19.4 ± 0.5|
|Remote broadband / scroll / warm|1979.1|1188.9|4217.3|0.0|0.0|0|0|56.7 ± 5.8|19.6 ± 0.4|
|Mobile / paged / cold|1919.9|1188.9|4158.1|0.0|0.0|0|1|66.7 ± 5.8|18.8 ± 1.3|
|Mobile / paged / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|66.7 ± 11.5|19.2 ± 1.1|
|Mobile / scroll / cold|1979.1|1188.9|4217.4|0.0|0.0|0|0|80.0 ± 20.0|19.6 ± 0.7|
|Mobile / scroll / warm|1979.1|1188.9|4217.4|0.0|0.0|0|0|56.7 ± 11.5|19.5 ± 0.4|
|Poor connection / paged / cold|1919.9|1188.9|4158.4|0.0|0.0|0|1|70.0 ± 17.3|18.3 ± 2.1|
|Poor connection / paged / warm|1860.7|1188.9|4099.1|0.0|0.0|0|2|50.0 ± 10.0|19.1 ± 1.3|
|Poor connection / scroll / cold|1979.1|1188.9|4217.6|0.0|0.0|0|0|63.3 ± 15.3|19.3 ± 1.2|
|Poor connection / scroll / warm|1979.1|1188.9|4217.5|0.0|0.0|0|0|56.7 ± 5.8|19.8 ± 0.9|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Localhost / paged / cold|3|272.0 ± 90.2|26.2 ± 6.7|
|Localhost / paged / warm|3|210.7 ± 6.1|30.0 ± 7.6|
|Localhost / scroll / cold|3|221.3 ± 44.2|33.2 ± 4.6|
|Localhost / scroll / warm|3|222.7 ± 33.3|34.9 ± 8.2|
|LAN / paged / cold|3|305.3 ± 35.9|28.1 ± 9.2|
|LAN / paged / warm|3|269.3 ± 16.7|30.2 ± 6.3|
|LAN / scroll / cold|3|312.0 ± 4.0|33.0 ± 5.6|
|LAN / scroll / warm|3|289.3 ± 24.1|32.9 ± 5.9|
|Remote broadband / paged / cold|3|913.3 ± 62.8|31.4 ± 8.6|
|Remote broadband / paged / warm|3|674.7 ± 37.2|30.8 ± 7.5|
|Remote broadband / scroll / cold|3|910.7 ± 45.0|31.2 ± 4.6|
|Remote broadband / scroll / warm|3|709.3 ± 11.5|31.3 ± 4.5|
|Mobile / paged / cold|3|2533.3 ± 741.8|30.9 ± 2.9|
|Mobile / paged / warm|3|1848.0 ± 161.3|31.1 ± 3.3|
|Mobile / scroll / cold|3|2122.7 ± 100.1|34.1 ± 5.2|
|Mobile / scroll / warm|3|1905.3 ± 132.0|33.4 ± 3.4|
|Poor connection / paged / cold|3|6229.3 ± 271.5|30.0 ± 5.0|
|Poor connection / paged / warm|3|7285.3 ± 1493.1|30.6 ± 5.0|
|Poor connection / scroll / cold|3|6446.7 ± 865.4|31.9 ± 1.4|
|Poor connection / scroll / warm|3|8940.0 ± 314.0|31.9 ± 3.0|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|0.0|182.0|116.2|0.0|759.0|0.0|0.0|
|Localhost / paged / warm|0.0|152.4|100.7|0.0|759.0|0.0|0.0|
|Localhost / scroll / cold|0.0|161.7|79.7|0.0|759.0|0.0|0.0|
|Localhost / scroll / warm|0.0|166.5|82.3|0.0|759.0|0.0|0.0|
|LAN / paged / cold|0.0|243.1|56.0|0.0|759.0|0.0|0.0|
|LAN / paged / warm|0.0|214.3|48.0|0.0|759.0|0.0|0.0|
|LAN / scroll / cold|0.0|255.8|56.9|0.0|759.0|0.0|0.0|
|LAN / scroll / warm|0.0|240.6|44.4|0.0|759.0|0.0|0.0|
|Remote broadband / paged / cold|0.0|876.9|144.9|0.0|759.0|0.0|0.0|
|Remote broadband / paged / warm|0.0|620.9|118.8|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / cold|0.0|878.8|163.2|0.0|759.0|0.0|0.0|
|Remote broadband / scroll / warm|0.0|656.7|115.7|0.0|759.0|0.0|0.0|
|Mobile / paged / cold|0.0|2467.7|47.7|0.0|759.0|0.0|0.0|
|Mobile / paged / warm|0.0|1787.6|42.6|0.0|759.0|0.0|0.0|
|Mobile / scroll / cold|0.0|2066.7|50.2|0.0|759.0|0.0|0.0|
|Mobile / scroll / warm|0.0|1850.6|40.9|0.0|759.0|0.0|0.0|
|Poor connection / paged / cold|0.0|6171.9|43.9|0.0|759.0|0.0|0.0|
|Poor connection / paged / warm|0.0|7232.4|40.4|0.0|759.0|0.0|0.0|
|Poor connection / scroll / cold|0.0|6393.7|51.5|0.0|759.0|0.0|0.0|
|Poor connection / scroll / warm|0.0|8889.4|55.1|0.0|759.0|0.0|0.0|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least 250 ms. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Localhost / paged / cold|0.3|0 / 18|0|
|Localhost / paged / warm|0.7|0 / 18|0|
|Localhost / scroll / cold|1.0|0 / 18|0|
|Localhost / scroll / warm|1.0|0 / 18|0|
|LAN / paged / cold|0.7|0 / 18|0|
|LAN / paged / warm|1.0|0 / 18|0|
|LAN / scroll / cold|1.7|0 / 18|0|
|LAN / scroll / warm|1.0|0 / 18|0|
|Remote broadband / paged / cold|2.0|0 / 18|0|
|Remote broadband / paged / warm|0.3|0 / 18|0|
|Remote broadband / scroll / cold|1.7|0 / 18|0|
|Remote broadband / scroll / warm|1.3|0 / 18|0|
|Mobile / paged / cold|1.3|0 / 18|0|
|Mobile / paged / warm|0.7|2 / 18|2|
|Mobile / scroll / cold|1.0|1 / 18|1|
|Mobile / scroll / warm|0.3|2 / 18|2|
|Poor connection / paged / cold|0.3|10 / 18|10|
|Poor connection / paged / warm|1.3|6 / 18|6|
|Poor connection / scroll / cold|1.0|10 / 18|10|
|Poor connection / scroll / warm|2.3|8 / 18|8|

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
qdisc netem 8008: root refcnt 2 limit 1000 delay 2.5ms rate 100Mbit seed 827
 Sent 55420846 bytes 50362 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Remote broadband** · 50 ms added · 50 Mbps · 0% loss

```
qdisc netem 8009: root refcnt 2 limit 1000 delay 25ms rate 50Mbit seed 827
 Sent 55889434 bytes 57462 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Mobile** · 100 ms added · 10 Mbps · 0.5% loss

```
qdisc netem 800a: root refcnt 2 limit 1000 delay 50ms loss 0.5% rate 10Mbit seed 827
 Sent 55930844 bytes 57653 pkt (dropped 213, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 800b: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 56053561 bytes 59233 pkt (dropped 936, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```


## CBZ extraction

Open, sort, inflate one rotating page and close took 1859.1 ± 49.6 µs/op.

```
goos: linux
goarch: amd64
pkg: ohara/src
cpu: 12th Gen Intel(R) Core(TM) i5-12400F
BenchmarkExtract-12    	     349	   1920403 ns/op	   15747 B/op	     132 allocs/op
BenchmarkExtract-12    	     327	   1897575 ns/op	   15767 B/op	     132 allocs/op
BenchmarkExtract-12    	     325	   1801054 ns/op	   15443 B/op	     132 allocs/op
BenchmarkExtract-12    	     333	   1851443 ns/op	   15604 B/op	     132 allocs/op
BenchmarkExtract-12    	     308	   1824807 ns/op	   15793 B/op	     132 allocs/op
PASS
```

## Journey comparison

Previous Chrome 159.0.8154.58 at `b62c53c5af7ad6713c65885d40996ce38a94ac08`. Current Chrome 159.0.8154.59.
Means across matched modes and visits. Journey includes scripted pauses through the first visible page of the next chapter. Traffic includes the settling period. Stalls are sequential turns of at least 250 ms.

|Profile|Run|Journeys|Journey s|First ms|Turn ms|Burst ms|Switch ms|Stalls|KiB|
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost|Previous|12|2.67|199|32|157|57|0/72|4971|
|Localhost|Current|12|2.77|260|36|163|69|0/72|4217|
|LAN|Previous|12|2.89|343|33|157|130|0/72|4514|
|LAN|Current|12|2.85|290|36|162|109|0/72|4217|
|Remote broadband|Previous|12|3.77|1001|33|156|355|0/72|4385|
|Remote broadband|Current|12|3.64|894|37|160|300|0/72|4217|
|Mobile|Previous|12|7.06|3255|80|171|1105|5/72|4468|
|Mobile|Current|12|5.59|2089|67|231|839|5/72|4203|
|Poor connection|Previous|12|23.63|11791|569|1754|4625|21/72|4278|
|Poor connection|Current|12|22.39|7220|934|3182|4340|34/72|4173|

## Median change in ms versus b62c53c5af7ad6713c65885d40996ce38a94ac08

Positive means slower. Check browser, machine and sample counts before attribution.

|Group|First|Turn|Burst|Switch|
|---|---:|---:|---:|---:|
|Localhost / paged / cold|+46.7|+4.5|+16.4|+0.0|
|Localhost / paged / warm|+51.6|+9.6|+10.8|+8.2|
|Localhost / scroll / cold|+50.0|+1.7|+0.4|+12.3|
|Localhost / scroll / warm|+57.1|+3.1|+1.2|+20.5|
|LAN / paged / cold|-3.7|+10.9|+1.4|-34.6|
|LAN / paged / warm|-19.2|+11.0|+16.8|-13.1|
|LAN / scroll / cold|-95.9|+1.5|+2.4|-2.1|
|LAN / scroll / warm|-104.0|+2.0|+9.6|-26.2|
|Remote broadband / paged / cold|-70.7|+14.6|+16.3|-80.6|
|Remote broadband / paged / warm|-58.9|+8.0|-1.1|-75.2|
|Remote broadband / scroll / cold|-34.2|-1.6|-4.8|-61.7|
|Remote broadband / scroll / warm|-404.2|+2.8|-0.5|-72.5|
|Mobile / paged / cold|-739.9|+0.5|+76.3|-339.4|
|Mobile / paged / warm|-672.0|+13.3|+10.7|-58.9|
|Mobile / scroll / cold|-2046.8|+1.9|-1.3|-290.9|
|Mobile / scroll / warm|-1536.8|+0.4|+101.8|-627.2|
|Poor connection / paged / cold|-4174.5|+324.2|+2267.5|-607.3|
|Poor connection / paged / warm|-1419.7|+0.6|+1660.2|-801.6|
|Poor connection / scroll / cold|-7090.5|+604.6|+657.7|-232.2|
|Poor connection / scroll / warm|-6855.4|+6.3|+2164.9|+2276.1|
