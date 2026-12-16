// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, slice C).

//go:build windows

package main

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processMemoryCounters is PROCESS_MEMORY_COUNTERS of psapi.h.
type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

var getProcessMemoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// workingSet is the process's working set now, in bytes (0 if it cannot be read).
func workingSet() uint64 {
	var c processMemoryCounters
	c.Cb = uint32(unsafe.Sizeof(c))
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return 0
	}
	if r, _, _ := getProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb)); r == 0 {
		return 0
	}
	return uint64(c.WorkingSetSize)
}

// memGauge measures how much working set the process gains while one unit draws (spec 3.4, peak_mb). The working set
// is sampled every 20 ms while the unit draws, so a short peak between samples can be missed.
type memGauge struct {
	before uint64
	mu     *sync.Mutex
	peak   *uint64
	stop   chan struct{}
}

func beginMem() memGauge {
	g := memGauge{before: workingSet(), mu: &sync.Mutex{}, peak: new(uint64), stop: make(chan struct{})}
	go func() {
		t := time.NewTicker(20 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-g.stop:
				return
			case <-t.C:
				w := workingSet()
				g.mu.Lock()
				*g.peak = max(*g.peak, w)
				g.mu.Unlock()
			}
		}
	}()
	return g
}

func (g memGauge) peakMB() int {
	close(g.stop)
	g.mu.Lock()
	p := max(*g.peak, workingSet())
	g.mu.Unlock()
	if p <= g.before {
		return 0
	}
	return int((p - g.before) >> 20)
}

// residentMB is the process's working set now.
func residentMB() int { return int(workingSet() >> 20) }
