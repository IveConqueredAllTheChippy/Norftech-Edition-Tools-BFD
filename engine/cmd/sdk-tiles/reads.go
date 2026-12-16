// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, slice C).

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	"github.com/xypwn/filediver/cmd/sdk-tiles/cache"
	"github.com/xypwn/filediver/stingray"
)

type partKey struct {
	id   stingray.FileID
	data stingray.DataType
}

// reader opens the files of one build, read only, remembers the SHA-256 of each part it has seen (the build does
// not change while the helper runs), and writes down which parts the unit being drawn asked for.
type reader struct {
	dd *stingray.DataDir

	mu   sync.Mutex
	sums map[partKey]string
	cur  map[partKey]string // reads of the unit in progress; nil when none
}

func newReader(dd *stingray.DataDir) *reader {
	return &reader{dd: dd, sums: map[partKey]string{}}
}

// get is the resource function of the renderer and the prober.
func (r *reader) get(id stingray.FileID, typ stingray.DataType) ([]byte, bool, error) {
	b, err := r.dd.Read(id, typ)
	if errors.Is(err, stingray.ErrFileNotExist) || errors.Is(err, stingray.ErrFileDataTypeNotExist) {
		r.note(partKey{id, typ}, "")
		return nil, false, nil
	}
	if err == nil {
		k := partKey{id, typ}
		r.mu.Lock()
		s, seen := r.sums[k]
		r.mu.Unlock()
		if !seen {
			h := sha256.Sum256(b)
			s = hex.EncodeToString(h[:])
		}
		r.note(k, s)
	}
	return b, err == nil, err
}

func (r *reader) note(k partKey, sum string) {
	r.mu.Lock()
	r.sums[k] = sum
	if r.cur != nil {
		r.cur[k] = sum
	}
	r.mu.Unlock()
}

// touch records that the unit in progress depends on every part of a file, without decoding it (a texture a
// cache already holds is not read again by the renderer, but the tile still depends on it).
func (r *reader) touch(id stingray.FileID) {
	for typ := stingray.DataMain; typ < stingray.NumDataType; typ++ {
		r.sum(partKey{id, typ}, true)
	}
}

// sum gives the SHA-256 of one part of a file ("" if it does not exist), reading it only the first time.
func (r *reader) sum(k partKey, record bool) string {
	r.mu.Lock()
	s, ok := r.sums[k]
	r.mu.Unlock()
	if !ok {
		b, err := r.dd.Read(k.id, k.data)
		switch {
		case err == nil:
			h := sha256.Sum256(b)
			s = hex.EncodeToString(h[:])
		case errors.Is(err, stingray.ErrFileNotExist) || errors.Is(err, stingray.ErrFileDataTypeNotExist):
			s = ""
		default:
			s = "unreadable" // the same answer every time, so the key stays stable
		}
		r.mu.Lock()
		r.sums[k] = s
		r.mu.Unlock()
	}
	if record {
		r.mu.Lock()
		if r.cur != nil {
			r.cur[k] = s
		}
		r.mu.Unlock()
	}
	return s
}

// sumOf is cache.Store.Valid's view of this build.
func (r *reader) sumOf(rd cache.Read) string {
	var name, typ stingray.Hash
	if _, err := fmt.Sscanf(rd.Name, "%x", &name.Value); err != nil {
		return "?"
	}
	if _, err := fmt.Sscanf(rd.Type, "%x", &typ.Value); err != nil {
		return "?"
	}
	return r.sum(partKey{stingray.FileID{Name: name, Type: typ}, stingray.DataType(rd.Data)}, false)
}

// sessionTextures are textures the renderer loads once and then keeps for every later tile (the material detailer
// array, the speedtree normal lookup). Only the first tile would show them as read, so every tile's key names them.
var sessionTextures = []string{
	"content/art_shared/textures/customization/material_library/detail_tilers/customization_detail_tiler_array",
	"content/art_shared/textures/fibonacci_normal_lut",
}

func (r *reader) begin() {
	r.mu.Lock()
	r.cur = map[partKey]string{}
	r.mu.Unlock()
	for _, n := range sessionTextures {
		r.touch(stingray.NewFileID(stingray.Sum(n), stingray.Sum("texture")))
	}
}

// end returns what the unit read.
func (r *reader) end() []cache.Read {
	r.mu.Lock()
	cur := r.cur
	r.cur = nil
	r.mu.Unlock()
	out := make([]cache.Read, 0, len(cur))
	for k, s := range cur {
		out = append(out, cache.Read{Name: fmt.Sprintf("%016x", k.id.Name.Value), Type: fmt.Sprintf("%016x", k.id.Type.Value), Data: int(k.data), Sum: s})
	}
	return out
}
