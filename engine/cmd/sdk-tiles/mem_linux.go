// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, slice C).

//go:build linux

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// memGauge measures how much resident memory the process gains while one unit draws (spec 3.4, peak_mb).
type memGauge struct {
	before uint64 // resident KB at the start
	reset  bool   // the peak counter was reset for this unit
}

func beginMem() memGauge {
	g := memGauge{reset: os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) == nil}
	g.before = statusKB("VmRSS:")
	return g
}

// peakMB is the highest resident size reached since beginMem, less the size at the start.
func (g memGauge) peakMB() int {
	peak := statusKB("VmRSS:")
	if g.reset {
		peak = max(peak, statusKB("VmHWM:"))
	}
	if peak <= g.before {
		return 0
	}
	return int((peak - g.before) >> 10)
}

func statusKB(field string) uint64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), field); ok {
			v, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return v
		}
	}
	return 0
}

// residentMB is the process's resident memory now.
func residentMB() int { return int(statusKB("VmRSS:") >> 10) }
