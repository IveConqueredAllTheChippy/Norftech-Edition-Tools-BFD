// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, requirement R3).

// Package limits checks counts and sizes that come from game data before they size an allocation.
package limits

import (
	"errors"
	"fmt"
)

// ErrTooBig is returned for a count that cannot be right.
var ErrTooBig = errors.New("count does not fit")

// Fit reports an error unless count items of itemSize bytes fit in available bytes.
func Fit(count, itemSize, available uint64) error {
	if itemSize != 0 && count > available/itemSize {
		return fmt.Errorf("%w: %d items of %d bytes in %d bytes", ErrTooBig, count, itemSize, available)
	}
	return nil
}

// Range reports an error unless [offset, offset+count) lies inside a list of length n.
func Range(offset, count uint32, n int) error {
	if n < 0 || uint64(offset)+uint64(count) > uint64(n) {
		return fmt.Errorf("%w: range %d+%d in a list of %d", ErrTooBig, offset, count, n)
	}
	return nil
}
