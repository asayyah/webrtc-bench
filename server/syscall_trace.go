// SPDX-FileCopyrightText: 2023 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

//go:build linux
// +build linux

package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// SyscallMetrics tracks system call and I/O statistics for the process.
// These metrics help identify kernel-level bottlenecks in the UDP path.
//
// Note: Full syscall tracing requires root privileges and tools like:
//   - eBPF (using bcc/bpftrace)
//   - perf_event_open
//   - strace
//
// This implementation provides basic I/O metrics available from /proc without root.
type SyscallMetrics struct {
	// I/O syscall counts (from /proc/self/io)
	ReadSyscalls  uint64 // Number of read() syscalls
	WriteSyscalls uint64 // Number of write() syscalls
	ReadBytes     uint64 // Bytes read via syscalls
	WriteBytes    uint64 // Bytes written via syscalls

	// Context switches (from /proc/self/stat)
	VoluntaryCtxSwitches   uint64 // Voluntary context switches
	InvoluntaryCtxSwitches uint64 // Involuntary context switches
}

// readProcIO reads I/O statistics from /proc/self/io
// Returns syscall counts and byte counts for read/write operations
func readProcIO() (readSyscalls, writeSyscalls, readBytes, writeBytes uint64, err error) {
	file, err := os.Open("/proc/self/io")
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) != 2 {
			continue
		}

		value, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}

		switch parts[0] {
		case "syscr:": // System call read count
			readSyscalls = value
		case "syscw:": // System call write count
			writeSyscalls = value
		case "read_bytes:": // Bytes read
			readBytes = value
		case "write_bytes:": // Bytes written
			writeBytes = value
		}
	}

	return readSyscalls, writeSyscalls, readBytes, writeBytes, scanner.Err()
}

// readProcStat reads context switch statistics from /proc/self/status
func readProcStat() (voluntary, involuntary uint64, err error) {
	file, err := os.Open("/proc/self/status")
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}

		value, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}

		switch parts[0] {
		case "voluntary_ctxt_switches:":
			voluntary = value
		case "nonvoluntary_ctxt_switches:":
			involuntary = value
		}
	}

	return voluntary, involuntary, scanner.Err()
}

// getSyscallMetrics reads current syscall metrics from /proc
func getSyscallMetrics() (*SyscallMetrics, error) {
	readSyscalls, writeSyscalls, readBytes, writeBytes, err := readProcIO()
	if err != nil {
		return nil, fmt.Errorf("failed to read /proc/self/io: %w", err)
	}

	voluntary, involuntary, err := readProcStat()
	if err != nil {
		return nil, fmt.Errorf("failed to read /proc/self/status: %w", err)
	}

	return &SyscallMetrics{
		ReadSyscalls:           readSyscalls,
		WriteSyscalls:          writeSyscalls,
		ReadBytes:              readBytes,
		WriteBytes:             writeBytes,
		VoluntaryCtxSwitches:   voluntary,
		InvoluntaryCtxSwitches: involuntary,
	}, nil
}

// syscallMetricsLogger writes syscall metrics to CSV at 1Hz.
// Outputs syscall counts, I/O bytes, and context switches.
//
// CSV Format:
//   timestamp,read_syscalls_per_sec,write_syscalls_per_sec,read_mbps,write_mbps,voluntary_ctx_switches,involuntary_ctx_switches
//
// Note: Rates are calculated as deltas between samples.
func syscallMetricsLogger() {
	file, err := os.OpenFile("syscall-metrics.csv", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644) // nolint: gosec
	if err != nil {
		// If we can't access /proc (non-Linux or insufficient permissions), silently skip
		// This allows the server to run on systems where syscall tracing isn't available
		fmt.Printf("Warning: Could not create syscall-metrics.csv: %v\n", err)
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			panic(err)
		}
	}()

	// Write CSV header
	header := "timestamp,read_syscalls_per_sec,write_syscalls_per_sec,read_mbps,write_mbps,voluntary_ctx_switches_per_sec,involuntary_ctx_switches_per_sec\n"
	if _, err := file.WriteString(header); err != nil {
		panic(err)
	}

	ticker := time.NewTicker(1 * time.Second) // 1Hz sampling
	defer ticker.Stop()

	syncTicker := time.NewTicker(3 * time.Second)
	defer syncTicker.Stop()

	lastMetrics, err := getSyscallMetrics()
	if err != nil {
		fmt.Printf("Warning: Could not read syscall metrics: %v\n", err)
		return
	}
	lastTime := time.Now()

	for {
		select {
		case <-ticker.C:
			currentMetrics, err := getSyscallMetrics()
			if err != nil {
				// Log error but continue
				fmt.Printf("Warning: Could not read syscall metrics: %v\n", err)
				continue
			}
			currentTime := time.Now()

			elapsed := currentTime.Sub(lastTime).Seconds()
			if elapsed == 0 {
				continue
			}

			// Calculate rates
			readSyscallsPerSec := float64(currentMetrics.ReadSyscalls-lastMetrics.ReadSyscalls) / elapsed
			writeSyscallsPerSec := float64(currentMetrics.WriteSyscalls-lastMetrics.WriteSyscalls) / elapsed

			readBytesDelta := currentMetrics.ReadBytes - lastMetrics.ReadBytes
			writeBytesDelta := currentMetrics.WriteBytes - lastMetrics.WriteBytes

			readMbps := (float64(readBytesDelta) * 8.0) / (1_000_000.0 * elapsed)
			writeMbps := (float64(writeBytesDelta) * 8.0) / (1_000_000.0 * elapsed)

			voluntaryPerSec := float64(currentMetrics.VoluntaryCtxSwitches-lastMetrics.VoluntaryCtxSwitches) / elapsed
			involuntaryPerSec := float64(currentMetrics.InvoluntaryCtxSwitches-lastMetrics.InvoluntaryCtxSwitches) / elapsed

			// Write metrics row
			if _, err := fmt.Fprintf(file,
				"%s,%.0f,%.0f,%.2f,%.2f,%.0f,%.0f\n",
				currentTime.Format(time.RFC3339Nano),
				readSyscallsPerSec,
				writeSyscallsPerSec,
				readMbps,
				writeMbps,
				voluntaryPerSec,
				involuntaryPerSec,
			); err != nil {
				panic(err)
			}

			lastMetrics = currentMetrics
			lastTime = currentTime

		case <-syncTicker.C:
			// Periodic sync to disk
			if err := file.Sync(); err != nil {
				panic(err)
			}
		}
	}
}

// Advanced syscall tracing options (require root privileges):
//
// 1. Using eBPF with bcc-tools:
//    - Install: apt-get install bpfcc-tools
//    - Trace syscalls: sudo trace-bpfcc 'do_sys_open "%s", arg1'
//    - Count syscalls: sudo funccount-bpfcc 'sys_*'
//
// 2. Using perf_event_open:
//    - Requires CAP_PERFMON or CAP_SYS_ADMIN
//    - Can count specific syscalls with hardware precision
//    - Example: perf stat -e 'syscalls:sys_enter_recvfrom' -p <pid>
//
// 3. Using strace for detailed tracing:
//    - strace -c -p <pid>  # Count syscalls
//    - strace -T -p <pid>  # Show time spent in each syscall
//    - High overhead, not suitable for production
//
// For UDP performance analysis, focus on:
//    - recvfrom/recvmmsg: UDP packet reads
//    - sendto/sendmsg: UDP packet writes
//    - futex: Lock contention
//    - sched_yield: CPU scheduling issues
