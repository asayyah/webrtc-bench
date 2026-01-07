// SPDX-FileCopyrightText: 2023 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

//go:build !js
// +build !js

package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"time"
)

// UDPMetrics tracks UDP-level performance metrics for the WebRTC server.
// All counters use atomic operations for thread-safe access.
//
// Note: Full instrumentation requires hooks into the Pion ICE/DTLS layers.
// This provides the infrastructure and can be extended when hooks are available.
type UDPMetrics struct {
	// Packet counters (atomic for thread safety)
	packetsReceived atomic.Uint64 // Total UDP packets received
	packetsSent     atomic.Uint64 // Total UDP packets sent
	bytesReceived   atomic.Uint64 // Total bytes received
	bytesSent       atomic.Uint64 // Total bytes sent

	// Per-layer latencies (in nanoseconds)
	// These require instrumentation hooks in the Pion stack
	iceReadLatencyNs  atomic.Int64 // ICE layer read latency
	muxLatencyNs      atomic.Int64 // RFC7983 mux processing latency
	srtpDecryptNs     atomic.Int64 // SRTP decryption time
	srtpEncryptNs     atomic.Int64 // SRTP encryption time

	// Buffer metrics
	// These would be populated by hooks into packetio.Buffer
	iceQueueDepth atomic.Int32 // ICE layer queue depth
	muxQueueDepth atomic.Int32 // Mux layer queue depth

	// Lock contention metrics (nanoseconds spent waiting)
	addressMapLockNs atomic.Int64 // Time spent waiting on address map lock
}

// Global metrics instance
var udpMetrics = &UDPMetrics{}

// RecordPacketReceived increments the received packet counter.
// Call this from UDP read operations.
func (m *UDPMetrics) RecordPacketReceived(bytes int) {
	m.packetsReceived.Add(1)
	m.bytesReceived.Add(uint64(bytes))
}

// RecordPacketSent increments the sent packet counter.
// Call this from UDP write operations.
func (m *UDPMetrics) RecordPacketSent(bytes int) {
	m.packetsSent.Add(1)
	m.bytesSent.Add(uint64(bytes))
}

// RecordICEReadLatency records the latency of an ICE layer read operation.
func (m *UDPMetrics) RecordICEReadLatency(latency time.Duration) {
	m.iceReadLatencyNs.Store(latency.Nanoseconds())
}

// RecordMuxLatency records the latency of RFC7983 mux processing.
func (m *UDPMetrics) RecordMuxLatency(latency time.Duration) {
	m.muxLatencyNs.Store(latency.Nanoseconds())
}

// RecordSRTPDecryptLatency records SRTP decryption time.
func (m *UDPMetrics) RecordSRTPDecryptLatency(latency time.Duration) {
	m.srtpDecryptNs.Store(latency.Nanoseconds())
}

// RecordSRTPEncryptLatency records SRTP encryption time.
func (m *UDPMetrics) RecordSRTPEncryptLatency(latency time.Duration) {
	m.srtpEncryptNs.Store(latency.Nanoseconds())
}

// UpdateICEQueueDepth updates the current ICE queue depth.
func (m *UDPMetrics) UpdateICEQueueDepth(depth int32) {
	m.iceQueueDepth.Store(depth)
}

// UpdateMuxQueueDepth updates the current mux queue depth.
func (m *UDPMetrics) UpdateMuxQueueDepth(depth int32) {
	m.muxQueueDepth.Store(depth)
}

// RecordAddressMapLockWait records time spent waiting on address map lock.
func (m *UDPMetrics) RecordAddressMapLockWait(duration time.Duration) {
	m.addressMapLockNs.Add(duration.Nanoseconds())
}

// udpMetricsSnapshot captures metrics at a point in time
type udpMetricsSnapshot struct {
	timestamp        time.Time
	packetsReceived  uint64
	packetsSent      uint64
	bytesReceived    uint64
	bytesSent        uint64
	iceReadLatencyUs float64
	muxLatencyUs     float64
	srtpDecryptUs    float64
	srtpEncryptUs    float64
	iceQueueDepth    int32
	muxQueueDepth    int32
}

// snapshot captures current metrics values
func (m *UDPMetrics) snapshot() udpMetricsSnapshot {
	return udpMetricsSnapshot{
		timestamp:        time.Now(),
		packetsReceived:  m.packetsReceived.Load(),
		packetsSent:      m.packetsSent.Load(),
		bytesReceived:    m.bytesReceived.Load(),
		bytesSent:        m.bytesSent.Load(),
		iceReadLatencyUs: float64(m.iceReadLatencyNs.Load()) / 1000.0,
		muxLatencyUs:     float64(m.muxLatencyNs.Load()) / 1000.0,
		srtpDecryptUs:    float64(m.srtpDecryptNs.Load()) / 1000.0,
		srtpEncryptUs:    float64(m.srtpEncryptNs.Load()) / 1000.0,
		iceQueueDepth:    m.iceQueueDepth.Load(),
		muxQueueDepth:    m.muxQueueDepth.Load(),
	}
}

// udpMetricsLogger writes UDP performance metrics to CSV at 10Hz (100ms intervals).
// Outputs packet rates, bandwidth, queue depths, and layer latencies.
//
// CSV Format:
//   timestamp,pps_rx,pps_tx,mbps_rx,mbps_tx,ice_queue,mux_queue,ice_latency_us,mux_latency_us,srtp_decrypt_us,srtp_encrypt_us
//
// Note: pps (packets per second) and mbps (megabits per second) are calculated
// as rates between samples, not instantaneous values.
func udpMetricsLogger() {
	file, err := os.OpenFile("udp-metrics.csv", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644) // nolint: gosec
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			panic(err)
		}
	}()

	// Write CSV header
	header := "timestamp,pps_rx,pps_tx,mbps_rx,mbps_tx,ice_queue,mux_queue,ice_latency_us,mux_latency_us,srtp_decrypt_us,srtp_encrypt_us\n"
	if _, err := file.WriteString(header); err != nil {
		panic(err)
	}

	ticker := time.NewTicker(100 * time.Millisecond) // 10Hz sampling
	defer ticker.Stop()

	syncTicker := time.NewTicker(3 * time.Second)
	defer syncTicker.Stop()

	var lastSnapshot udpMetricsSnapshot
	lastSnapshot = udpMetrics.snapshot()

	for {
		select {
		case <-ticker.C:
			currentSnapshot := udpMetrics.snapshot()

			// Calculate elapsed time since last sample
			elapsed := currentSnapshot.timestamp.Sub(lastSnapshot.timestamp).Seconds()
			if elapsed == 0 {
				continue // Avoid division by zero
			}

			// Calculate rates (per second)
			ppsRx := float64(currentSnapshot.packetsReceived-lastSnapshot.packetsReceived) / elapsed
			ppsTx := float64(currentSnapshot.packetsSent-lastSnapshot.packetsSent) / elapsed

			bytesRxDelta := currentSnapshot.bytesReceived - lastSnapshot.bytesReceived
			bytesTxDelta := currentSnapshot.bytesSent - lastSnapshot.bytesSent

			mbpsRx := (float64(bytesRxDelta) * 8.0) / (1_000_000.0 * elapsed) // Convert to megabits per second
			mbpsTx := (float64(bytesTxDelta) * 8.0) / (1_000_000.0 * elapsed)

			// Write metrics row
			if _, err := fmt.Fprintf(file,
				"%s,%.0f,%.0f,%.2f,%.2f,%d,%d,%.3f,%.3f,%.3f,%.3f\n",
				currentSnapshot.timestamp.Format(time.RFC3339Nano),
				ppsRx,
				ppsTx,
				mbpsRx,
				mbpsTx,
				currentSnapshot.iceQueueDepth,
				currentSnapshot.muxQueueDepth,
				currentSnapshot.iceReadLatencyUs,
				currentSnapshot.muxLatencyUs,
				currentSnapshot.srtpDecryptUs,
				currentSnapshot.srtpEncryptUs,
			); err != nil {
				panic(err)
			}

			lastSnapshot = currentSnapshot

		case <-syncTicker.C:
			// Periodic sync to disk
			if err := file.Sync(); err != nil {
				panic(err)
			}
		}
	}
}

// Note: To fully populate these metrics, instrumentation hooks are needed in:
//
// 1. ICE Layer (github.com/pion/ice/v4):
//    - Wrap UDPConn.ReadFrom() to measure read latency
//    - Track address map lock contention in udp_mux.go
//    - Monitor candidate queue depth
//
// 2. Mux Layer (github.com/pion/webrtc/v4/internal/mux):
//    - Instrument readLoop() to measure mux latency
//    - Track endpoint buffer depths
//
// 3. SRTP Layer (github.com/pion/srtp/v3):
//    - Measure encrypt/decrypt operations
//
// For now, these metrics can be manually updated from application code
// or via wrapper functions around WebRTC operations.
