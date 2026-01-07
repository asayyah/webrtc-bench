#!/bin/bash
# SPDX-FileCopyrightText: 2023 The Pion community <https://pion.ly>
# SPDX-License-Identifier: MIT

# Profile Collection Script for webrtc-bench
# This script collects various performance profiles from a running server

set -e

SERVER_URL="http://localhost:8080"
PROFILE_DIR="profiles_$(date +%Y%m%d_%H%M%S)"
CPU_DURATION=${1:-30}  # Default 30 seconds for CPU profile

echo "================================================"
echo "webrtc-bench Profile Collection Tool"
echo "================================================"
echo "Server URL: $SERVER_URL"
echo "Output directory: $PROFILE_DIR"
echo "CPU profile duration: ${CPU_DURATION}s"
echo ""

# Check if server is running
if ! curl -s "${SERVER_URL}/debug/pprof/" > /dev/null; then
    echo "❌ ERROR: Server not running at $SERVER_URL"
    echo "   Please start the server first: go run main.go"
    exit 1
fi

echo "✅ Server is running"
echo ""

# Create output directory
mkdir -p "$PROFILE_DIR"
cd "$PROFILE_DIR"

echo "Collecting profiles..."
echo ""

# 1. CPU Profile (takes time)
echo "📊 [1/6] CPU Profile (${CPU_DURATION}s)..."
echo "         This shows where CPU time is spent"
curl -s "${SERVER_URL}/debug/pprof/profile?seconds=${CPU_DURATION}" > cpu.prof
echo "         ✅ Saved to cpu.prof"

# 2. Heap Profile
echo "📊 [2/6] Heap Profile..."
echo "         This shows memory allocation patterns"
curl -s "${SERVER_URL}/debug/pprof/heap" > heap.prof
echo "         ✅ Saved to heap.prof"

# 3. Allocs Profile
echo "📊 [3/6] Allocs Profile..."
echo "         This shows all allocations (past and present)"
curl -s "${SERVER_URL}/debug/pprof/allocs" > allocs.prof
echo "         ✅ Saved to allocs.prof"

# 4. Mutex Profile
echo "📊 [4/6] Mutex Contention Profile..."
echo "         This shows lock contention hotspots"
curl -s "${SERVER_URL}/debug/pprof/mutex" > mutex.prof
echo "         ✅ Saved to mutex.prof"

# 5. Block Profile
echo "📊 [5/6] Goroutine Blocking Profile..."
echo "         This shows where goroutines block"
curl -s "${SERVER_URL}/debug/pprof/block" > block.prof
echo "         ✅ Saved to block.prof"

# 6. Goroutine Dump
echo "📊 [6/6] Goroutine Stack Traces..."
echo "         This shows all goroutine states"
curl -s "${SERVER_URL}/debug/pprof/goroutine" > goroutine.prof
echo "         ✅ Saved to goroutine.prof"

echo ""
echo "================================================"
echo "✅ All profiles collected successfully!"
echo "================================================"
echo "Location: $(pwd)"
echo ""
echo "Quick Analysis Commands:"
echo ""
echo "  # Interactive CPU profile viewer (opens browser)"
echo "  go tool pprof -http=:8081 cpu.prof"
echo ""
echo "  # Top CPU consumers"
echo "  go tool pprof -top cpu.prof"
echo ""
echo "  # Lock contention analysis"
echo "  go tool pprof -http=:8081 mutex.prof"
echo ""
echo "  # Memory allocation analysis"
echo "  go tool pprof -http=:8081 heap.prof"
echo ""
echo "  # Generate flame graph (requires flamegraph.pl)"
echo "  go tool pprof -raw cpu.prof | flamegraph.pl > flamegraph.svg"
echo ""
echo "Expected Bottlenecks to Look For:"
echo "  🔍 connWorker - Single-threaded UDP reader"
echo "  🔍 addressMapMu.Lock - Address map lock contention"
echo "  🔍 packetio.Buffer.Write - Excessive buffer copies"
echo ""
