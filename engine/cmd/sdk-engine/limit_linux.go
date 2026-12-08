package main

import "golang.org/x/sys/unix"

func imposeServeLimit() {
	const limit = 4 << 30
	_ = unix.Setrlimit(unix.RLIMIT_AS, &unix.Rlimit{Cur: limit, Max: limit})
}
