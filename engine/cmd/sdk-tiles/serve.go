// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, spec 3.3).

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"time"

	"github.com/xypwn/filediver/app/appconfig"
	"github.com/xypwn/filediver/catalogue/probe"
	"github.com/xypwn/filediver/cmd/sdk-tiles/cache"
	"github.com/xypwn/filediver/cmd/sdk-tiles/ctx"
	"github.com/xypwn/filediver/cmd/sdk-tiles/materials"
	"github.com/xypwn/filediver/cmd/sdk-tiles/previews"
	"github.com/xypwn/filediver/cmd/sdk-tiles/previews/common"
	"github.com/xypwn/filediver/cmd/sdk-tiles/proto"
	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
)

// helperVersion names what the helper draws with: the cache key includes it, so change it whenever a tile would come out
// differently (the reader, the shaders, the seeds), or old caches keep serving the old tiles as current.
const helperVersion = "sdk-tiles-0.7-detail-levels"

// session is an open build, a context to draw in, and the build's tile cache.
type session struct {
	c      *ctx.Context
	th     *previews.UnitThumbnails
	prober *probe.UnitProber
	dd     *stingray.DataDir
	rd     *reader
	store  *cache.Store
	prev   *cache.Store // the previous build's cache, read only; nil if none
	hidden bool

	lastSave time.Time
	unsaved  int
	stats    stats
	source   string // where the last answer of Render came from: drawn, cache, carried or slow-skipped
}

// stats counts where the tiles of a run came from; the command-line route reports them.
type stats struct {
	Drawn       []string // units drawn in this run
	Cached      []string // answered from this build's cache
	Carried     []string // copied from the previous build's cache
	SlowSkipped []string // slow units not drawn, waiting for a click
}

// sessionOptions are the cache options of a session.
type sessionOptions struct {
	visible  bool
	redraw   bool   // empty the cache first ("Redraw everything")
	previous string // the previous build's cache folder, or ""
}

// startError is a failure to start, with the fixed word the add-on shows for it.
type startError struct {
	word string
	err  error
}

func (e *startError) Error() string { return e.word + ": " + e.err.Error() }
func (e *startError) Unwrap() error { return e.err }

// startWord is the word for an error from openSession.
func startWord(err error) string {
	var se *startError
	if errors.As(err, &se) {
		return se.word
	}
	return proto.ErrNoGL43
}

func openSession(dataDir, cacheDir string, opt sessionOptions) (*session, error) {
	store, err := cache.Open(cacheDir, helperVersion)
	if err != nil {
		return nil, &startError{proto.ErrNoCache, err}
	}
	if opt.redraw {
		if err := store.Reset(); err != nil {
			return nil, &startError{proto.ErrNoCache, err}
		}
	}
	var prev *cache.Store
	if opt.previous != "" {
		if prev, err = cache.OpenRead(opt.previous); err != nil {
			return nil, &startError{proto.ErrNoCache, err}
		}
	}
	dd, err := stingray.OpenDataDir(context.Background(), dataDir, nil)
	if err != nil {
		return nil, &startError{proto.ErrNoBuild, err}
	}
	runtime.LockOSThread()
	c, err := ctx.New(!opt.visible)
	if err != nil {
		return nil, &startError{proto.ErrNoGL43, err}
	}
	full, thin := map[stingray.Hash]string{}, map[stingray.ThinHash]string{}
	for _, n := range hashes.ParseHashes(hashes.Hashes) {
		full[stingray.Sum(n)] = n
	}
	for _, n := range hashes.ParseHashes(hashes.ThinHashes) {
		thin[stingray.Sum(n).Thin()] = n
	}
	lookup := func(h stingray.Hash) string {
		if n := full[h]; n != "" {
			return n
		}
		return h.String()
	}
	lookupThin := func(h stingray.ThinHash) string {
		if n := thin[h]; n != "" {
			return n
		}
		return h.String()
	}
	rd := newReader(dd)
	getResource := rd.get
	materials.TextureUsed = func(name stingray.Hash) { rd.touch(stingray.NewFileID(name, stingray.Sum("texture"))) }
	previews.SetViewportLook("Classic")
	cfg := appconfig.Config{}
	th, err := previews.NewUnitThumbnails(getResource, func(id stingray.FileID) stingray.FileID { return id },
		common.ExtractorArmorParameters{ArmorSets: loadArmourSets(dataDir), SelectedArchives: func() []stingray.Hash { return nil }},
		lookup, lookupThin, &cfg)
	if err != nil {
		c.Close()
		return nil, &startError{proto.ErrNoGL43, err}
	}
	return &session{c: c, th: th, prober: &probe.UnitProber{GetResource: getResource, LookupThinHash: lookupThin}, dd: dd, rd: rd, store: store, prev: prev, hidden: !opt.visible, lastSave: time.Now()}, nil
}

// Slow limits (spec 3.4): a unit over either, or one that timed out, is drawn only on a click.
const (
	slowMs     = 1000
	slowPeakMB = 1024 // spec 16 P-2: a ceiling on what an unasked draw may take, not a fit to the largest unit
)

// Render answers one unit (proto.Renderer): from this build's cache, from the previous build's cache if none of the
// files its tile read has changed, or by drawing it. The tile is written to <cache>/tiles/<hash>.png: the file name is
// the validated hash only (R6).
func (s *session) Render(hash string, size int, click bool) proto.Tile {
	if !proto.ValidHash(hash) {
		return proto.Tile{Hash: hash, Error: proto.ErrBadHash}
	}
	if s.store.Valid(hash, size, s.rd.sumOf) {
		s.stats.Cached, s.source = append(s.stats.Cached, hash), "cache"
		return tileOf(hash, s.store.Units[hash], true)
	}
	slow := s.store.Units[hash].Slow || slowOverrides[hash]
	if s.prev != nil && s.prev.Helper == s.store.Helper {
		if s.prev.Valid(hash, size, s.rd.sumOf) {
			if err := s.carry(hash); err == nil {
				s.stats.Carried, s.source = append(s.stats.Carried, hash), "carried"
				return tileOf(hash, s.store.Units[hash], true)
			}
		}
		slow = slow || s.prev.Units[hash].Slow
	}
	if slow && !click {
		s.stats.SlowSkipped, s.source = append(s.stats.SlowSkipped, hash), "slow-skipped"
		return proto.Tile{Hash: hash, Slow: true}
	}
	t := s.draw(hash, size)
	s.stats.Drawn, s.source = append(s.stats.Drawn, hash), "drawn"
	return t
}

func tileOf(hash string, e cache.Entry, cached bool) proto.Tile {
	t := proto.Tile{Hash: hash, MsLoad: e.MsLoad, MsDraw: e.MsDraw, PeakMB: e.PeakMB, Error: e.Error, Slow: e.Slow, Cached: cached,
		Meshes: e.Meshes, Partial: e.Partial, Tris: e.Tris}
	if e.Error == "" {
		t.PNG = "tiles/" + hash + ".png"
	}
	return t
}

// carry copies a unit's tile and record from the previous build's cache.
func (s *session) carry(hash string) error {
	if s.prev.Units[hash].Error == "" {
		if err := s.store.CopyTile(s.prev, hash); err != nil {
			return err
		}
	}
	s.store.Units[hash] = s.prev.Units[hash]
	s.store.Reads[hash] = s.prev.Reads[hash]
	s.changed()
	return nil
}

func (s *session) draw(hash string, size int) proto.Tile {
	var v uint64
	fmt.Sscanf(hash, "%x", &v)
	s.th.SetSize(int32(size))
	path := s.store.TilePath(hash)
	s.rd.begin()
	mem := beginMem()
	start := time.Now()
	// The piece's look is the first archive's (spec 17); the import is asked for the same archive.
	if archive, ok := stingray.FirstArchive(s.dd.Files[stingray.NewFileID(stingray.Hash{Value: v}, stingray.Sum("unit"))]); ok {
		s.th.SetLookArchive(archive)
	} else {
		s.th.SetLookArchive(stingray.Hash{})
	}
	word, _, probeTime := drawOne(s.th, s.prober, stingray.Hash{Value: v}, path)
	elapsed := time.Since(start)
	peak := mem.peakMB()
	// Give back what the unit used, so memory does not grow from unit to unit (a build has thousands).
	s.th.ReleaseTextureData()
	debug.FreeOSMemory()
	reads := s.rd.end()

	timedOut := elapsed > proto.UnitTimeout
	if timedOut {
		// The draw cannot be interrupted; a unit that took longer than the limit is reported as timed out.
		word = "timeout"
	}
	if word != "drawn" {
		os.Remove(path) // never keep a picture the entry does not stand for
	}
	load := probeTime + s.th.LastLoad
	e := cache.Entry{
		Key:     cache.Key(s.store.Helper, size, reads),
		MsLoad:  load.Milliseconds(),
		MsDraw:  max(elapsed-load, 0).Milliseconds(),
		PeakMB:  peak,
		DrawnAt: time.Now().UTC().Format(time.RFC3339),
	}
	if word != "drawn" {
		e.Error = word
	}
	if word == "drawn" {
		e.Meshes = s.th.LastDrawn
		e.Partial = !slices.Equal(s.th.LastDrawn, s.th.LastExpected)
		e.Tris = s.th.LastTriangles
	}
	e.Slow = timedOut || e.MsLoad+e.MsDraw > slowMs || e.PeakMB > slowPeakMB
	s.store.Units[hash] = e
	s.store.Reads[hash] = reads
	s.changed()
	return tileOf(hash, e, false)
}

// changed notes an update of the cache and writes it out every 500 units or 30 seconds (the index and the
// reads are written whole, so a short interval would write gigabytes over a build). A kill loses what came after
// the last write; those units are drawn again.
func (s *session) changed() {
	s.unsaved++
	if s.unsaved >= 500 || time.Since(s.lastSave) > 30*time.Second {
		s.flush()
	}
}

// Close writes what has not been written yet. It is safe to call more than once.
func (s *session) Close() { s.flush() }

func (s *session) flush() {
	if s.unsaved == 0 {
		return
	}
	if err := s.store.Save(); err != nil {
		fmt.Fprintln(os.Stderr, "cache: could not write the index:", err)
		return
	}
	s.unsaved, s.lastSave = 0, time.Now()
}

// Ping gives the version and the GL renderer for the log.
func (s *session) Ping() map[string]string {
	return map[string]string{"version": helperVersion, "gl_renderer": s.c.Renderer, "gl_version": s.c.Version,
		"window": map[bool]string{true: "hidden", false: "visible"}[s.hidden]}
}

func serve(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	stdio := flags.Bool("stdio", false, "serve the line protocol on stdin and stdout")
	data := flags.String("data", "", "the build's data folder")
	cacheDir := flags.String("cache", "", "cache folder")
	previous := flags.String("previous", "", "the previous build's cache folder (read only)")
	redraw := flags.Bool("redraw", false, "empty the cache first")
	visible := flags.Bool("visible-window", false, "do not hide the window (for debugging)")
	flags.Parse(args)
	if !*stdio || *data == "" || *cacheDir == "" {
		return errors.New("serve needs --stdio, --data and --cache")
	}
	protocolOut := os.Stdout
	os.Stdout = os.Stderr // the ported code prints progress; stdout carries protocol lines only
	s, err := openSession(*data, *cacheDir, sessionOptions{visible: *visible, redraw: *redraw, previous: *previous})
	if err != nil {
		// Every request would get the same answer; say it once and stop.
		fmt.Fprintf(protocolOut, "{\"ok\":false,\"error\":%q}\n", startWord(err))
		return err
	}
	defer s.c.Close()
	defer s.Close()
	fmt.Fprintf(os.Stderr, "gl: %s (%s)\n", s.c.Renderer, s.c.Version)
	return proto.Serve(os.Stdin, protocolOut, s)
}
