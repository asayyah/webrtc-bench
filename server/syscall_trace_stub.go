// SPDX-FileCopyrightText: 2023 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

//go:build !linux
// +build !linux

package main

import "fmt"

// syscallMetricsLogger is a no-op on non-Linux platforms
func syscallMetricsLogger() {
	fmt.Println("Syscall metrics collection is only available on Linux")
	// Do nothing - syscall tracing not supported on this platform
	select {}
}
