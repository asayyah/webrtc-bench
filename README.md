<h1 align="center">
  <a href="https://pion.ly"><img src="./.github/pion-gopher-webrtc.png" alt="Pion WebRTC" height="250px"></a>
  <br>
  WebRTC Bench
  <br>
</h1>
<h4 align="center">WebRTC Server that generates usage reports, Web/CLI Clients included!</h4>
<p align="center">
  <a href="https://pion.ly"><img src="https://img.shields.io/badge/pion-webrtc-gray.svg?longCache=true&colorB=brightgreen" alt="Pion webrtc"></a>
  <a href="https://discord.gg/PngbdqpFbt"><img src="https://img.shields.io/badge/join-us%20on%20discord-gray.svg?longCache=true&logo=discord&colorB=brightblue" alt="join us on Discord"></a> <a href="https://bsky.app/profile/pion.ly"><img src="https://img.shields.io/badge/follow-us%20on%20bluesky-gray.svg?longCache=true&logo=bluesky&colorB=brightblue" alt="Follow us on Bluesky"></a>
  <br>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="License: MIT"></a>
</p>
<br>

`webrtc-bench` is a WebRTC server that plays a video file from disk, and then re-distributes via WebRTC. It generates performance metrics including CPU usage, peer connection counts, and detailed latency measurements for connection setup phases.

This repo contains a CLI WebRTC Client that will connect and perform the load test. This is done via a REST API hosted on `:8080/doSignaling`. You can also watch the video/load test via the web UI at `:8080/`,
it connects via the same REST API as the CLI.

### Running
* `git clone https://github.com/pion/webrtc-bench.git`
* `cd webrtc-bench/server`
* `ffmpeg -i $INPUT_FILE -g 30 -b:v 2M input.ivf`
* `go run main.go`

You can then access the Web UI at [http://localhost:8080](http://localhost:8080). This requires a browser that supports H264, this repo doesn't do any error handling around signaling failures.

You can also use the provided WebRTC CLI
* `cd webrtc-bench/client`
* `go run main.go localhost:8080`

### Performance Profiling

The server includes built-in Go pprof profiling support for performance analysis. When the server starts, it automatically enables mutex and block profiling and exposes profiling endpoints at `http://localhost:8080/debug/pprof/`.

#### Quick Start - Automated Profile Collection

Use the provided script to collect all profile types at once:

```bash
cd webrtc-bench/server
./collect_profiles.sh [cpu_duration_seconds]
```

This will create a timestamped directory with 6 profile types:
- **cpu.prof** - CPU usage hotspots
- **heap.prof** - Memory allocation patterns
- **allocs.prof** - All allocations (past and present)
- **mutex.prof** - Lock contention analysis
- **block.prof** - Goroutine blocking events
- **goroutine.prof** - All goroutine stack traces

#### Manual Profile Collection

Collect individual profiles with curl:

```bash
# CPU profile (30 seconds)
curl http://localhost:8080/debug/pprof/profile?seconds=30 > cpu.prof

# Memory heap
curl http://localhost:8080/debug/pprof/heap > heap.prof

# Mutex contention
curl http://localhost:8080/debug/pprof/mutex > mutex.prof

# Goroutine blocking
curl http://localhost:8080/debug/pprof/block > block.prof
```

#### Analyzing Profiles

Interactive web viewer (recommended):
```bash
go tool pprof -http=:8081 cpu.prof
```

Command-line analysis:
```bash
# Top CPU consumers
go tool pprof -top cpu.prof

# Show call graph
go tool pprof -web cpu.prof

# Compare two profiles
go tool pprof -base=baseline.prof current.prof
```

#### Expected Bottlenecks

When analyzing profiles, look for these known performance areas:
- **connWorker** - Single-threaded UDP reader in ICE mux
- **addressMapMu.Lock** - Address map lock contention
- **packetio.Buffer.Write** - Buffer copy overhead

### Output Files

The benchmark generates five CSV files with performance data:

#### report.csv (Server)
System-level metrics collected every 3 seconds:
```
timestamp, peerConnectionCount, cpuUsage, droppedLatencyMeasurements
2020-12-15T13:59:23-08:00, 1, 17.878028, 0
2020-12-15T13:59:26-08:00, 0, 35.101254, 0
2020-12-15T13:59:29-08:00, 1, 12.565718, 0
```

#### server-latencies.csv (Server)
Detailed WebRTC connection setup timing from server perspective:
```
timestamp,type,latencyMs
2026-01-02T19:33:57.714Z,signaling_processing,13.391
2026-01-02T19:33:57.714Z,sdp_offer_processing,6.587
2026-01-02T19:33:57.714Z,sdp_answer_creation,0.365
2026-01-02T19:33:57.715Z,ice_gathering,0.255
2026-01-02T19:33:57.825Z,ice_connection,122.588
2026-01-02T19:33:57.979Z,dtls_handshake,153.612
```

**Server Metrics:**
- `signaling_processing`: Total signaling time (offer → answer)
- `sdp_offer_processing`: SDP offer parsing time
- `sdp_answer_creation`: SDP answer generation time
- `ice_gathering`: ICE candidate gathering time
- `ice_connection`: Time from connection start to ICE connected
- `dtls_handshake`: DTLS handshake completion time

#### client-latencies.csv (Client)
Connection setup timing from client perspective:
```
timestamp,type,latencyMs
2026-01-02T11:33:57.706Z,ice_gathering,5001.234
2026-01-02T11:33:57.706Z,signaling_rtt,72.456
2026-01-02T11:33:57.811Z,ice_connection,5183.789
2026-01-02T11:33:57.916Z,dtls_handshake,104.123
2026-01-02T11:33:57.916Z,media_ready,5287.912
```

**Client Metrics:**
- `ice_gathering`: ICE candidate gathering time
- `signaling_rtt`: Round-trip time for signaling exchange
- `ice_connection`: Total time to ICE connected
- `dtls_handshake`: DTLS handshake completion time
- `media_ready`: Total connection setup time

#### udp-metrics.csv (Server)
UDP-level performance metrics collected at 10Hz (100ms intervals):
```
timestamp,pps_rx,pps_tx,mbps_rx,mbps_tx,ice_queue,mux_queue,ice_latency_us,mux_latency_us,srtp_decrypt_us,srtp_encrypt_us
2026-01-07T10:15:23.456Z,5432,5428,43.46,43.42,0,0,0.000,0.000,0.000,0.000
2026-01-07T10:15:23.556Z,5389,5391,43.11,43.13,0,0,0.000,0.000,0.000,0.000
```

**UDP Metrics:**
- `pps_rx` / `pps_tx`: Packets per second (received/transmitted)
- `mbps_rx` / `mbps_tx`: Megabits per second (received/transmitted)
- `ice_queue` / `mux_queue`: Queue depths (requires instrumentation hooks)
- Layer latencies: Per-layer processing times in microseconds (requires instrumentation hooks)

Note: Queue depths and layer latencies require instrumentation of the Pion WebRTC stack. The infrastructure is in place but hooks need to be added to populate these metrics.

#### syscall-metrics.csv (Server, Linux only)
System call statistics collected at 1Hz (1 second intervals):
```
timestamp,read_syscalls_per_sec,write_syscalls_per_sec,read_mbps,write_mbps,voluntary_ctx_switches_per_sec,involuntary_ctx_switches_per_sec
2026-01-07T10:15:23.000Z,10864,10856,86.91,86.85,245,12
2026-01-07T10:15:24.000Z,10792,10788,86.34,86.30,251,15
```

**Syscall Metrics:**
- `read_syscalls_per_sec` / `write_syscalls_per_sec`: System call rates for I/O operations
- `read_mbps` / `write_mbps`: I/O bandwidth through syscalls
- `voluntary_ctx_switches_per_sec`: Voluntary context switches (yielding CPU)
- `involuntary_ctx_switches_per_sec`: Involuntary context switches (preempted)

High involuntary context switch rates may indicate CPU contention. This file is only generated on Linux systems.

All latency measurements are recorded with sub-millisecond precision.

### Results
The following graph was generated from the `results.csv` that was generated by the server. The client was run from another EC2 instance in the same VPC.
The Y Axis is the CPU Usage, and the X Axis is the count of PeerConnections. This was run on a `m4.2xlarge (Intel(R) Xeon(R) CPU E5-2686 v4 @ 2.30GHz)`

<img src="./.github/plot.png" alt="Results Graph">

### FAQ
#### What codec/bitrate was being distributed
This is controlled by what video you use. You can go as high (or low) as you want.

#### What SRTP Cipher was used
SRTP_AEAD_AES_128_GCM

#### What Congestion Control/Feedback is used
None, on purpose.

Pion by design allows the user to specify what they want. We are distributing a video feed that is already encoded, and has a very small keyframe-interval so these things don't help us.

When setting up the PeerConnection you have full control of the RTP/RTCP pipelines, so users can add TWCC/NACK/FEC in a way that works for them.

#### I want to talk about cool WebRTC stuff!
Join the [Pion Discord](https://discord.gg/PngbdqpFbt)!

### Community
Pion has an active community on the [Discord](https://discord.gg/PngbdqpFbt).

Follow the [Pion Bluesky](https://bsky.app/profile/pion.ly) or [Pion Twitter](https://twitter.com/_pion) for project updates and important WebRTC news.

We are always looking to support **your projects**. Please reach out if you have something to build!

If you need commercial support or don't want to use public methods you can contact us at [team@pion.ly](mailto:team@pion.ly)

### License
MIT License - see [LICENSE](LICENSE) for full text
