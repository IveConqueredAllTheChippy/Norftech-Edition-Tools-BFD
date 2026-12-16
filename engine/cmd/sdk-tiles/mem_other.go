// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, slice C).

//go:build !linux && !windows

package main

import "runtime"

// memGauge on systems without /proc: the growth of the memory the Go runtime has taken from the system.
// This undercounts memory held outside Go (the GL driver), so the owner's Windows run reads it with that in mind.
type memGauge struct{ before uint64 }

func beginMem() memGauge {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return memGauge{before: m.Sys}
}

func (g memGauge) peakMB() int {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	if m.Sys <= g.before {
		return 0
	}
	return int((m.Sys - g.before) >> 20)
}

// residentMB is the memory the Go runtime has taken from the system (no /proc here).
func residentMB() int {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int(m.Sys >> 20)
}
