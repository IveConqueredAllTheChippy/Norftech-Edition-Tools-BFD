package proto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct {
	mu    sync.Mutex
	drawn []string
}

func (f *fake) Render(h string, size int, click bool) Tile {
	f.mu.Lock()
	f.drawn = append(f.drawn, h)
	f.mu.Unlock()
	return Tile{Hash: h, PNG: "tiles/" + h + ".png"}
}
func (f *fake) Ping() map[string]string { return map[string]string{"version": "test"} }
func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.drawn)
}

// run sends the input, waits until the renderer has drawn wantDrawn units, then ends the input.
// (The end of input drops queued work, so the test has to wait for what it expects.)
func run(t *testing.T, input string, wantDrawn int) (replies []map[string]any, f *fake) {
	t.Helper()
	f = &fake{}
	var out syncBuffer
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Serve(pr, &out, f) }()
	io.WriteString(pw, input)
	for i := 0; f.count() < wantDrawn; i++ {
		if i > 500 {
			t.Fatalf("only %d of %d units were drawn", f.count(), wantDrawn)
		}
		time.Sleep(10 * time.Millisecond)
	}
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("reply is not JSON: %q", line)
		}
		replies = append(replies, m)
	}
	return
}

const ok1 = "0123456789abcdef"

func render(id int, units ...string) string {
	b, _ := json.Marshal(map[string]any{"id": id, "cmd": "render", "args": map[string]any{"units": units, "size": 140}})
	return string(b) + "\n"
}

func TestRenderAndPing(t *testing.T) {
	rep, f := run(t, render(1, ok1)+`{"id":2,"cmd":"ping"}`+"\n", 1)
	if len(rep) != 2 || rep[0]["ok"] != true || len(f.drawn) != 1 {
		t.Fatalf("%v %v", rep, f.drawn)
	}
}

// R5: a line of 2 MB, a request with 3,000 units, and malformed JSON each give an error reply, and the helper stays up.
func TestHostileInputGivesErrorsAndTheHelperStaysUp(t *testing.T) {
	long := `{"id":1,"cmd":"ping","pad":"` + strings.Repeat("x", 2<<20) + `"}` + "\n"
	many := make([]string, 3000)
	for i := range many {
		many[i] = ok1
	}
	input := long + "{not json\n" + render(2, many...) + render(3, "../../etc/passwd") + render(4, "ABCDEF0123456789") + render(5, ok1)
	rep, f := run(t, input, 1)
	want := []string{ErrLineTooLong, ErrBadJSON, ErrTooManyUnit, ErrBadHash, ErrBadHash}
	for i, w := range want {
		if rep[i]["error"] != w {
			t.Errorf("reply %d: %v, want error %q", i, rep[i], w)
		}
	}
	if len(f.drawn) != 1 || f.drawn[0] != ok1 {
		t.Errorf("the valid request after the bad ones was not served: %v", f.drawn)
	}
	for _, m := range rep {
		if e, _ := m["error"].(string); e != "" && strings.ContainsAny(e, " :/") {
			t.Errorf("error is not a fixed word: %q", e)
		}
	}
}

// R6: a hash that is not 16 lowercase hex characters never reaches the renderer.
func TestOnlyHexHashesAreAccepted(t *testing.T) {
	for _, bad := range []string{"", "xyz", ok1 + "0", "0123456789abcde", "0123456789ABCDEF", "0123456789abcd/f", "..\\..\\0123456789ab"} {
		if ValidHash(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if !ValidHash(ok1) {
		t.Error("a good hash was refused")
	}
}

type blocking struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	n       int32
}

func (b *blocking) calls() int { return int(atomic.LoadInt32(&b.n)) }

func (b *blocking) Render(h string, size int, click bool) Tile {
	atomic.AddInt32(&b.n, 1)
	b.once.Do(func() { close(b.started) })
	<-b.release
	return Tile{Hash: h, PNG: "tiles/" + h + ".png"}
}
func (b *blocking) Ping() map[string]string { return nil }

// The queue holds at most MaxUnits units: with a unit drawing, 1,500 queued and 1,500 more are refused with
// "queue-full"; the first two are then served in order.
func TestQueueLimit(t *testing.T) {
	units := make([]string, 1500)
	for i := range units {
		units[i] = fmt.Sprintf("%016x", i)
	}
	pr, pw := io.Pipe()
	var out syncBuffer
	b := &blocking{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- Serve(pr, &out, b) }()
	io.WriteString(pw, render(1, units[:1]...))
	<-b.started
	io.WriteString(pw, render(2, units...))
	io.WriteString(pw, render(3, units...))
	io.WriteString(pw, `{"id":4,"cmd":"ping"}`+"\n") // handled after the line before it: the reader has seen request 3
	time.Sleep(200 * time.Millisecond)
	close(b.release)
	for i := 0; strings.Count(out.String(), `"tiles"`) < 2; i++ {
		if i > 500 {
			t.Fatalf("the first two requests were not served: %.300s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	io.WriteString(pw, `{"id":5,"cmd":"stop"}`+"\n")
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Count(text, ErrQueueFull) != 1 {
		t.Fatalf("want exactly one queue-full reply, got: %.300s", text)
	}
	if strings.Count(text, `"tiles"`) != 2 {
		t.Fatalf("want the first two requests served: %.300s", text)
	}
}

func TestCancelDropsQueuedRequests(t *testing.T) {
	pr, pw := io.Pipe()
	var out syncBuffer
	b := &blocking{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- Serve(pr, &out, b) }()
	io.WriteString(pw, render(1, ok1))
	<-b.started
	io.WriteString(pw, render(2, ok1))
	io.WriteString(pw, `{"id":3,"cmd":"cancel","args":{"ids":[2]}}`+"\n")
	time.Sleep(200 * time.Millisecond)
	close(b.release)
	io.WriteString(pw, `{"id":4,"cmd":"stop"}`+"\n")
	pw.Close()
	<-done
	if !strings.Contains(out.String(), `"cancelled":true`) {
		t.Fatalf("request 2 was not dropped: %.300s", out.String())
	}
}

func TestSizeIsChecked(t *testing.T) {
	b, _ := json.Marshal(map[string]any{"id": 1, "cmd": "render", "args": map[string]any{"units": []string{ok1}, "size": 100000}})
	rep, f := run(t, string(b)+"\n", 0)
	if rep[0]["error"] != ErrBadSize || len(f.drawn) != 0 {
		t.Fatalf("%v %v", rep, f.drawn)
	}
}

// B-1: "stop" and the end of input drop everything still queued; only the unit in progress is finished.
func TestStopAndEndOfInputDropTheQueue(t *testing.T) {
	for _, how := range []string{"stop", "eof"} {
		pr, pw := io.Pipe()
		var out syncBuffer
		b := &blocking{started: make(chan struct{}), release: make(chan struct{})}
		done := make(chan error, 1)
		go func() { done <- Serve(pr, &out, b) }()
		io.WriteString(pw, render(1, ok1))
		<-b.started
		io.WriteString(pw, render(2, "1123456789abcdef", "2123456789abcdef"))
		io.WriteString(pw, render(3, "3123456789abcdef"))
		if how == "stop" {
			io.WriteString(pw, `{"id":4,"cmd":"stop"}`+"\n")
		}
		pw.Close() // either way the reader has seen everything before it ends
		time.Sleep(100 * time.Millisecond)
		close(b.release)
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the helper did not leave", how)
		}
		if n := strings.Count(out.String(), `"tiles"`); n != 1 {
			t.Fatalf("%s: want only the unit in progress answered, got %d tile replies: %.300s", how, n, out.String())
		}
	}
}

// A request with several units stops between units once "stop" is read.
func TestStopEndsARequestBetweenUnits(t *testing.T) {
	pr, pw := io.Pipe()
	var out syncBuffer
	b := &blocking{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- Serve(pr, &out, b) }()
	io.WriteString(pw, render(1, ok1, "1123456789abcdef", "2123456789abcdef"))
	<-b.started
	io.WriteString(pw, `{"id":2,"cmd":"stop"}`+"\n")
	time.Sleep(100 * time.Millisecond)
	close(b.release)
	<-done
	if b.calls() != 1 {
		t.Fatalf("units drawn after stop: %d", b.calls())
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
