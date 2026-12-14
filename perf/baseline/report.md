# Ohara reader benchmark

[Interpretation and ranked investigations](findings.md)

Commit `b62c53c5af7ad6713c65885d40996ce38a94ac08` · 2026-12-14T05:20:05.925570+00:00 · 60 journeys
Windows-11-10.0.26300-SP0 · WSL 6.18.33.2-microsoft-standard-WSL2 · 12th Gen Intel(R) Core(TM) i5-12400F · 12 threads · 15.8 GiB
Chrome 159.0.8154.58 · Node v24.22.1 · go version go1.27.3 windows/amd64 · Python 3.14.7

## Reader latency in milliseconds

First, burst and switch show mean ± sample SD. Turns pool sequential inputs only. Nearest-rank p95 and p99 both select the maximum below 20 observations.

|Profile / mode / cache|Runs|First|Turns|p50|p95|p99|Turn mean ± SD|Burst|Switch|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|3|209.9 ± 19.9|18|26.6|51.5|51.5|28.8 ± 9.3|152.9 ± 7.9|60.8 ± 4.0|
|Localhost / paged / warm|3|197.5 ± 12.2|18|30.7|53.9|53.9|35.1 ± 10.9|161.3 ± 12.8|56.6 ± 5.1|
|Localhost / scroll / cold|3|196.7 ± 6.4|18|31.2|38.6|38.6|31.6 ± 4.9|161.0 ± 10.4|54.9 ± 6.6|
|Localhost / scroll / warm|3|193.5 ± 15.2|18|32.1|39.8|39.8|33.2 ± 4.3|153.5 ± 7.3|56.7 ± 3.5|
|LAN / paged / cold|3|317.8 ± 17.6|18|26.7|49.4|49.4|31.7 ± 10.6|159.0 ± 2.8|139.7 ± 1.6|
|LAN / paged / warm|3|285.8 ± 15.3|18|31.2|52.9|52.9|35.8 ± 11.3|159.0 ± 9.1|126.6 ± 18.0|
|LAN / scroll / cold|3|394.6 ± 29.5|18|31.7|38.9|38.9|31.3 ± 5.0|158.5 ± 0.5|119.4 ± 17.3|
|LAN / scroll / warm|3|373.4 ± 36.8|18|31.2|44.4|44.4|32.5 ± 6.0|150.4 ± 3.5|133.5 ± 4.4|
|Remote broadband / paged / cold|3|1079.4 ± 25.2|18|30.9|52|52|33.7 ± 9.8|155.5 ± 9.3|362.1 ± 1.6|
|Remote broadband / paged / warm|3|732.6 ± 7.5|18|31.6|55.5|55.5|36.2 ± 11.7|156.1 ± 9.0|338.8 ± 44.5|
|Remote broadband / scroll / cold|3|1098.0 ± 54.5|18|32.7|43.5|43.5|33.1 ± 5.1|154.6 ± 7.4|361.9 ± 46.9|
|Remote broadband / scroll / warm|3|1092.6 ± 33.7|18|29.2|37.5|37.5|30.4 ± 4.5|158.3 ± 2.0|358.7 ± 5.4|
|Mobile / paged / cold|3|2829.1 ± 435.5|18|46.6|863.4|863.4|85.9 ± 194.3|156.4 ± 1.1|1076.4 ± 336.1|
|Mobile / paged / warm|3|2534.7 ± 14.8|18|32.9|53.3|53.3|38.4 ± 10.0|154.4 ± 7.8|938.2 ± 363.4|
|Mobile / scroll / cold|3|4198.9 ± 900.8|18|32.3|826.1|826.1|75.4 ± 187.4|220.8 ± 102.1|992.3 ± 357.2|
|Mobile / scroll / warm|3|3455.2 ± 132.4|18|32.5|933.2|933.2|121.0 ± 231.9|153.6 ± 10.9|1414.2 ± 404.4|
|Poor connection / paged / cold|3|9961.9 ± 1279.7|18|31.6|4646.9|4646.9|714.7 ± 1429.6|1049.9 ± 1206.0|4400.1 ± 1632.4|
|Poor connection / paged / warm|3|7923.9 ± 323.2|18|44.9|3901.8|3901.8|745.6 ± 1195.3|1902.4 ± 1502.6|5621.4 ± 1948.9|
|Poor connection / scroll / cold|3|13616.3 ± 3053.1|18|31.3|2542.7|2542.7|500.9 ± 835.4|2805.6 ± 933.0|3762.8 ± 1663.8|
|Poor connection / scroll / warm|3|15663.0 ± 803.6|18|30.1|2082.2|2082.2|316.1 ± 665.5|1257.6 ± 390.4|4715.5 ± 1515.3|

## Traffic and server cost

Per-journey means in KiB, including HTTP response overhead where Chrome reports it. Ch 1 covers all ten pages. Ch 2 covers the switch and subsequent background loads. Repeat GETs count identical URLs with nonzero transfer after the first transfer. Failures and browser cancellations are totals.

|Profile / mode / cache|Ch 1|Ch 2|All|Repeats|Repeat KiB|Failed|Canceled|CPU ms|End RSS MiB|
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|1979.1|1188.9|4382.6|11.0|167.0|0|0|66.7 ± 11.5|19.0 ± 1.3|
|Localhost / paged / warm|1979.1|1188.9|4382.6|11.0|167.0|0|0|60.0 ± 10.0|19.6 ± 1.0|
|Localhost / scroll / cold|3166.9|1188.9|5549.2|17.0|1354.8|0|0|76.7 ± 5.8|19.6 ± 0.5|
|Localhost / scroll / warm|3166.9|1188.9|5570.4|17.0|1354.8|0|0|83.3 ± 5.8|19.7 ± 0.4|
|LAN / paged / cold|1979.1|1188.9|4367.4|10.0|151.8|0|0|50.0 ± 10.0|18.9 ± 1.0|
|LAN / paged / warm|1979.1|1188.9|4367.4|10.0|151.8|0|0|50.0 ± 10.0|19.3 ± 0.4|
|LAN / scroll / cold|2303.1|1188.9|4749.9|12.7|733.9|0|13|60.0 ± 0.0|19.5 ± 0.3|
|LAN / scroll / warm|2183.5|1188.9|4571.8|11.0|356.2|0|15|60.0 ± 10.0|19.6 ± 0.2|
|Remote broadband / paged / cold|1979.1|1188.9|4408.6|11.0|657.9|0|0|43.3 ± 5.8|19.0 ± 1.2|
|Remote broadband / paged / warm|1979.1|1188.9|4352.2|9.0|136.6|0|0|40.0 ± 0.0|19.6 ± 0.7|
|Remote broadband / scroll / cold|1979.1|1188.9|4388.8|10.7|404.9|0|18|50.0 ± 0.0|19.5 ± 0.4|
|Remote broadband / scroll / warm|1979.1|1188.9|4390.7|10.7|404.9|0|18|53.3 ± 5.8|19.6 ± 0.3|
|Mobile / paged / cold|1979.1|1188.9|4335.2|8.3|369.4|0|0|43.3 ± 5.8|18.9 ± 1.0|
|Mobile / paged / warm|1979.1|1188.9|4342.2|8.7|126.6|0|0|43.3 ± 15.3|19.3 ± 0.5|
|Mobile / scroll / cold|2042.2|1188.9|4478.8|12.3|974.1|0|17|53.3 ± 11.5|19.2 ± 0.5|
|Mobile / scroll / warm|2366.9|1188.9|4714.9|9.3|499.2|0|12|43.3 ± 5.8|19.3 ± 0.5|
|Poor connection / paged / cold|1905.1|1188.9|4172.2|2.3|30.4|0|1|50.0 ± 10.0|18.4 ± 2.0|
|Poor connection / paged / warm|1905.1|1188.9|4155.1|1.3|263.2|0|1|46.7 ± 5.8|18.9 ± 1.0|
|Poor connection / scroll / cold|2105.5|1188.9|4372.8|2.7|642.6|0|16|56.7 ± 11.5|19.2 ± 0.8|
|Poor connection / scroll / warm|2168.6|1188.9|4412.5|2.0|447.7|0|15|50.0 ± 0.0|19.4 ± 0.5|

## Browser rendering

Element Timing reports first-image render time from initial navigation including reload. Only entries with positive load and render times count. Last column covers the visible image readiness check through decode and two animation frames for sequential turns.

|Profile / mode / cache|First paint samples|First image ms|Turn readiness to frames ms|
|---|---:|---:|---:|
|Localhost / paged / cold|3|199.6 ± 44.5|23.2 ± 5.9|
|Localhost / paged / warm|3|155.8 ± 2.7|27.7 ± 6.4|
|Localhost / scroll / cold|3|176.7 ± 10.7|31.3 ± 4.9|
|Localhost / scroll / warm|3|178.7 ± 14.5|32.9 ± 4.4|
|LAN / paged / cold|3|325.8 ± 14.5|25.5 ± 6.8|
|LAN / paged / warm|3|299.4 ± 11.1|27.5 ± 5.6|
|LAN / scroll / cold|3|398.0 ± 30.3|31.0 ± 5.0|
|LAN / scroll / warm|3|374.8 ± 37.0|32.2 ± 5.9|
|Remote broadband / paged / cold|3|1091.2 ± 35.4|27.3 ± 5.8|
|Remote broadband / paged / warm|3|745.6 ± 5.8|28.1 ± 6.7|
|Remote broadband / scroll / cold|3|1095.6 ± 46.1|32.8 ± 5.0|
|Remote broadband / scroll / warm|3|1094.3 ± 33.4|30.1 ± 4.5|
|Mobile / paged / cold|3|2841.3 ± 434.1|29.8 ± 4.5|
|Mobile / paged / warm|3|2546.7 ± 20.4|29.6 ± 3.8|
|Mobile / scroll / cold|3|4201.0 ± 901.5|31.1 ± 3.8|
|Mobile / scroll / warm|3|3450.7 ± 140.1|32.3 ± 4.8|
|Poor connection / paged / cold|3|9978.0 ± 1280.3|28.9 ± 3.9|
|Poor connection / paged / warm|3|7941.9 ± 324.7|29.6 ± 5.2|
|Poor connection / scroll / cold|3|13618.6 ± 3053.7|30.1 ± 4.5|
|Poor connection / scroll / warm|3|15665.1 ± 801.9|30.5 ± 4.9|

## Startup and duplicate requests

Means per journey. Reload covers initial navigation until the final document starts. Page 1 end uses the last matching Resource Timing completion before the visible frame check. Residual includes scheduling, decode and frames. Repeated chapter-one page starts include cancellations. Unknown counts requests without a completion or error event.

|Profile / mode / cache|Reload ms|Page 1 end ms|Residual ms|Repeated starts|Avatar KiB|Icon KiB|Unknown|
|---|---:|---:|---:|---:|---:|---:|---:|
|Localhost / paged / cold|37.0|122.4|87.5|0.0|759.0|182.2|0.3|
|Localhost / paged / warm|18.5|108.4|89.2|0.0|759.0|182.2|0.7|
|Localhost / scroll / cold|26.0|125.5|71.2|6.0|759.0|182.2|0.3|
|Localhost / scroll / warm|20.1|131.3|62.2|6.0|759.0|182.2|0.3|
|LAN / paged / cold|85.8|279.2|38.6|0.0|759.0|167.0|2.0|
|LAN / paged / warm|46.1|242.6|43.2|0.0|759.0|167.0|0.0|
|LAN / scroll / cold|75.3|355.6|39.0|6.0|812.3|172.1|2.7|
|LAN / scroll / warm|45.5|335.1|38.3|6.0|759.0|167.0|0.0|
|Remote broadband / paged / cold|357.9|1036.7|42.6|0.0|800.1|167.0|3.0|
|Remote broadband / paged / warm|224.3|685.3|47.3|0.0|759.0|151.8|0.0|
|Remote broadband / scroll / cold|345.0|1060.0|38.0|6.0|780.3|167.0|2.3|
|Remote broadband / scroll / warm|238.3|1053.9|38.7|6.0|782.2|167.0|0.3|
|Mobile / paged / cold|1007.9|2785.2|43.9|0.0|762.1|131.6|2.3|
|Mobile / paged / warm|529.4|2487.6|47.1|0.0|759.0|141.7|3.0|
|Mobile / scroll / cold|910.3|4158.4|40.6|6.0|807.0|167.0|1.0|
|Mobile / scroll / warm|549.4|3414.1|41.1|6.0|759.0|126.5|0.7|
|Poor connection / paged / cold|2162.0|9918.4|43.5|0.0|759.0|45.5|2.0|
|Poor connection / paged / warm|1783.2|7885.1|38.8|0.0|762.1|25.3|3.0|
|Poor connection / scroll / cold|2078.6|13575.9|40.4|6.0|779.4|25.3|4.7|
|Poor connection / scroll / warm|2027.8|15618.9|44.1|6.0|761.2|20.2|2.7|

## Delivery order and stalls

Later pages counts how many chapter-one images on average completed before page one. Only the last nonempty response per page counts. A slow turn takes at least the scripted 250 ms dwell. Overlap means the target response ended during that slow turn.

|Profile / mode / cache|Later pages|Slow turns / total|Overlap|
|---|---:|---:|---:|
|Localhost / paged / cold|0.3|0 / 18|0|
|Localhost / paged / warm|0.3|0 / 18|0|
|Localhost / scroll / cold|0.0|0 / 18|0|
|Localhost / scroll / warm|0.0|0 / 18|0|
|LAN / paged / cold|0.3|0 / 18|0|
|LAN / paged / warm|3.0|0 / 18|0|
|LAN / scroll / cold|1.7|0 / 18|0|
|LAN / scroll / warm|2.0|0 / 18|0|
|Remote broadband / paged / cold|1.3|0 / 18|0|
|Remote broadband / paged / warm|0.0|0 / 18|0|
|Remote broadband / scroll / cold|1.0|0 / 18|0|
|Remote broadband / scroll / warm|3.7|0 / 18|0|
|Mobile / paged / cold|0.7|1 / 18|1|
|Mobile / paged / warm|1.3|0 / 18|0|
|Mobile / scroll / cold|3.0|1 / 18|1|
|Mobile / scroll / warm|1.7|3 / 18|3|
|Poor connection / paged / cold|3.7|5 / 18|5|
|Poor connection / paged / warm|0.3|7 / 18|7|
|Poor connection / scroll / cold|1.3|6 / 18|6|
|Poor connection / scroll / warm|4.7|3 / 18|3|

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
qdisc netem 8005: root refcnt 2 limit 1000 delay 2.5ms rate 100Mbit seed 827
 Sent 65221881 bytes 63431 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 0b 0p requeues 0
```

**Remote broadband** · 50 ms added · 50 Mbps · 0% loss

```
qdisc netem 8006: root refcnt 2 limit 1000 delay 25ms rate 50Mbit seed 827
 Sent 62056769 bytes 66001 pkt (dropped 0, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Mobile** · 100 ms added · 10 Mbps · 0.5% loss

```
qdisc netem 8007: root refcnt 2 limit 1000 delay 50ms loss 0.5% rate 10Mbit seed 827
 Sent 63078126 bytes 67851 pkt (dropped 261, overlimits 0 requeues 0)
 backlog 396b 6p requeues 0
```

**Poor connection** · 200 ms added · 2 Mbps · 2% loss

```
qdisc netem 8008: root refcnt 2 limit 1000 delay 100ms loss 2% rate 2Mbit seed 827
 Sent 62521011 bytes 68464 pkt (dropped 1099, overlimits 0 requeues 0)
 backlog 528b 8p requeues 0
```


## CBZ extraction

Open, sort, inflate one rotating page and close took 905.4 ± 31.1 µs/op.

```
goos: linux
goarch: amd64
pkg: ohara/src
cpu: 12th Gen Intel(R) Core(TM) i5-12400F
BenchmarkExtract-12    	     670	    911740 ns/op	   15612 B/op	     132 allocs/op
BenchmarkExtract-12    	     680	    879151 ns/op	   15601 B/op	     132 allocs/op
BenchmarkExtract-12    	     690	    878768 ns/op	   15522 B/op	     132 allocs/op
BenchmarkExtract-12    	     674	    902498 ns/op	   15444 B/op	     132 allocs/op
BenchmarkExtract-12    	     608	    954712 ns/op	   15529 B/op	     132 allocs/op
PASS
```
