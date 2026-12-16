// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, spec 3.3).

// Package proto is the tile helper's line protocol: one JSON request per line on stdin, one JSON reply per line
// on stdout. It has no OpenGL in it, so the limits can be tested without a context. The renderer is an interface;
// Serve must run on the thread that owns the GL context, because it calls the renderer.
package proto

import (
	"bufio"
	"encoding/json"
	"io"
	"regexp"
	"sync"
	"time"
)

// Limits of the protocol (spec 3.3).
const (
	MaxLine     = 1 << 20          // bytes in one request line
	MaxUnits    = 2000             // units in one request, and in the queue at once
	UnitTimeout = 20 * time.Second // per-unit time; a unit that takes longer is reported as "timeout"
	MinSize     = 16
	MaxSize     = 512
)

// Error words. Replies carry these and never text from game data or from the request.
const (
	ErrLineTooLong = "line-too-long"
	ErrBadJSON     = "bad-json"
	ErrTooManyUnit = "too-many-units"
	ErrQueueFull   = "queue-full"
	ErrBadHash     = "bad-hash"
	ErrBadSize     = "bad-size"
	ErrUnknownCmd  = "unknown-cmd"
)

// Start-up words: the helper says one of these once, as {"ok":false,"error":<word>}, and ends.
const (
	ErrNoGL43  = "no-gl43"  // no OpenGL 4.3 context could be made
	ErrNoBuild = "no-build" // the game's data folder is missing or cannot be read
	ErrNoCache = "no-cache" // the cache folder cannot be made or written, or holds files that are not this cache's
)

// Tile is the result for one unit. Error is empty when PNG is set.
type Tile struct {
	Hash   string `json:"hash"`
	PNG    string `json:"png,omitempty"`
	MsLoad int64  `json:"ms_load"`
	MsDraw int64  `json:"ms_draw"`
	PeakMB int    `json:"peak_mb"`
	Error  string `json:"error,omitempty"`
	// Slow: the unit is marked slow. With no png and no error it was not drawn, because it is drawn only on a click.
	Slow bool `json:"slow,omitempty"`
	// Cached: the tile came from the cache (or was carried over from the previous build), nothing was drawn.
	Cached bool `json:"cached,omitempty"`
	// Meshes are the labels of the meshes drawn. Partial: they are not the meshes the import shows (one it lists could
	// not be drawn, or one more was), so the add-on badges the tile.
	Meshes  []string `json:"meshes,omitempty"`
	Partial bool     `json:"partial,omitempty"`
	// Tris counts the triangles drawn.
	Tris uint64 `json:"tris,omitempty"`
}

// Renderer draws tiles. Render is called one unit at a time.
type Renderer interface {
	Render(hash string, size int, click bool) Tile
	Ping() map[string]string
}

type request struct {
	ID   json.RawMessage `json:"id"`
	Cmd  string          `json:"cmd"`
	Args json.RawMessage `json:"args"`
}

type renderArgs struct {
	Units []string `json:"units"`
	Size  int      `json:"size"`
	// Click: the user asked for these units, so slow ones are drawn too.
	Click bool `json:"click"`
}

type cancelArgs struct {
	IDs []json.RawMessage `json:"ids"`
}

type reply struct {
	ID        json.RawMessage   `json:"id,omitempty"`
	OK        bool              `json:"ok"`
	Error     string            `json:"error,omitempty"`
	Tiles     []Tile            `json:"tiles,omitempty"`
	Cancelled bool              `json:"cancelled,omitempty"`
	Info      map[string]string `json:"info,omitempty"`
}

var hashRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ValidHash reports whether s is a unit hash as the cache and the protocol write it: 16 lowercase hex
// characters. Nothing else is used as a file name (R6).
func ValidHash(s string) bool { return hashRE.MatchString(s) }

type server struct {
	r   Renderer
	out io.Writer
	wmu sync.Mutex

	mu      sync.Mutex
	queue   []queued
	queued  int // units in the queue
	wake    chan struct{}
	stopped bool
}

type queued struct {
	id    json.RawMessage
	units []string
	size  int
	click bool
}

func (s *server) send(rep reply) {
	b, _ := json.Marshal(rep)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.out.Write(append(b, '\n'))
}

// Serve reads requests from in and answers on out until "stop" or the end of input. Requests are read by a
// goroutine, so "cancel" can drop queued work while a unit is drawing; the drawing itself runs here.
func Serve(in io.Reader, out io.Writer, r Renderer) error {
	s := &server{r: r, out: out, wake: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() {
		s.readLoop(in)
		s.halt()
		close(done)
	}()
	for {
		s.mu.Lock()
		if s.stopped {
			// stop and the end of input drop the queue; only the unit in progress was finished.
			s.mu.Unlock()
			return nil
		}
		if len(s.queue) == 0 {
			s.mu.Unlock()
			<-s.wake
			continue
		}
		q := s.queue[0]
		s.queue = s.queue[1:]
		s.queued -= len(q.units)
		s.mu.Unlock()
		tiles := make([]Tile, 0, len(q.units))
		for _, h := range q.units {
			tiles = append(tiles, s.r.Render(h, q.size, q.click))
			if s.isStopped() {
				break
			}
		}
		s.send(reply{ID: q.id, OK: true, Tiles: tiles})
	}
}

func (s *server) isStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

// halt tells the serving loop to leave after the unit in progress.
func (s *server) halt() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.kick()
}

func (s *server) kick() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// readLoop parses lines. A line longer than MaxLine is dropped whole and answered with an error; the loop goes on.
func (s *server) readLoop(in io.Reader) {
	br := bufio.NewReaderSize(in, 64*1024)
	for {
		line, tooLong, err := readLine(br)
		if tooLong {
			s.send(reply{Error: ErrLineTooLong})
		} else if len(line) > 0 {
			if s.handle(line) {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// readLine returns one line without its newline. If it is longer than MaxLine, the rest is read and thrown away.
func readLine(br *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		part, isPrefix, e := br.ReadLine()
		if e != nil {
			return line, tooLong, e
		}
		if !tooLong {
			if len(line)+len(part) > MaxLine {
				tooLong, line = true, nil
			} else {
				line = append(line, part...)
			}
		}
		if !isPrefix {
			return line, tooLong, nil
		}
	}
}

// handle answers one request line. It returns true on "stop".
func (s *server) handle(line []byte) bool {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		s.send(reply{Error: ErrBadJSON})
		return false
	}
	switch req.Cmd {
	case "ping":
		s.send(reply{ID: req.ID, OK: true, Info: s.r.Ping()})
	case "stop":
		s.send(reply{ID: req.ID, OK: true})
		return true
	case "cancel":
		var a cancelArgs
		if err := json.Unmarshal(req.Args, &a); err != nil {
			s.send(reply{ID: req.ID, Error: ErrBadJSON})
			return false
		}
		s.send(reply{ID: req.ID, OK: true})
		for _, q := range s.dropQueued(a.IDs) {
			s.send(reply{ID: q.id, OK: true, Cancelled: true})
		}
	case "render":
		var a renderArgs
		if err := json.Unmarshal(req.Args, &a); err != nil {
			s.send(reply{ID: req.ID, Error: ErrBadJSON})
			return false
		}
		if len(a.Units) > MaxUnits {
			s.send(reply{ID: req.ID, Error: ErrTooManyUnit})
			return false
		}
		if a.Size < MinSize || a.Size > MaxSize {
			s.send(reply{ID: req.ID, Error: ErrBadSize})
			return false
		}
		for _, h := range a.Units {
			if !ValidHash(h) {
				s.send(reply{ID: req.ID, Error: ErrBadHash})
				return false
			}
		}
		s.mu.Lock()
		if s.queued+len(a.Units) > MaxUnits {
			s.mu.Unlock()
			s.send(reply{ID: req.ID, Error: ErrQueueFull})
			return false
		}
		s.queue = append(s.queue, queued{id: req.ID, units: a.Units, size: a.Size, click: a.Click})
		s.queued += len(a.Units)
		s.mu.Unlock()
		s.kick()
	default:
		s.send(reply{ID: req.ID, Error: ErrUnknownCmd})
	}
	return false
}

// dropQueued removes the queued requests with these ids and returns them. Ids that are not queued are ignored,
// so nothing is remembered about them.
func (s *server) dropQueued(ids []json.RawMessage) []queued {
	s.mu.Lock()
	defer s.mu.Unlock()
	var dropped []queued
	kept := s.queue[:0:0]
	for _, q := range s.queue {
		hit := false
		for _, id := range ids {
			if string(id) == string(q.id) {
				hit = true
				break
			}
		}
		if hit {
			dropped = append(dropped, q)
			s.queued -= len(q.units)
		} else {
			kept = append(kept, q)
		}
	}
	s.queue = kept
	return dropped
}
